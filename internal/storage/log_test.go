package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeFixture(t *testing.T, w *Writer, buf []byte) {
	t.Helper()
	if n, err := w.Write(buf); err != nil || n != len(buf) {
		t.Fatal(n, err)
	}
}
func checkFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("bad data in %s, got %q want %q err %v", path, got, want, err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(path, "incorrect permissions")
	}
}
func fixture(path string) *Writer {
	w := NewWriter(path)
	w.limit = 4
	w.space = func(string) (uint64, bool) { return 5 << 30, true }
	return w
}

func TestContinuousRotationAndReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, NormalLog)
	base := filepath.Join(dir, Archive, NormalLog)
	w := fixture(path)
	writeFixture(t, w, []byte("aaaa"))
	writeFixture(t, w, []byte("bbbbccccddddeeeeff"))
	if w.Failed() {
		t.Fatal("unexpected log loss")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, []byte("ff"))
	checkFile(t, base+".1", []byte("eeee"))
	checkFile(t, base+".2", []byte("dddd"))
	checkFile(t, base+".3", []byte("cccc"))
	if _, err := os.Stat(base + ".4"); !os.IsNotExist(err) {
		t.Fatal("too many archives")
	}
	w = fixture(path)
	defer w.Close()
	writeFixture(t, w, []byte("ffgggg"))
	checkFile(t, path, []byte("gggg"))
	checkFile(t, base+".1", []byte("ffff"))
	checkFile(t, base+".3", []byte("dddd"))
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	w.check = time.Time{}
	writeFixture(t, w, []byte("ok"))
	checkFile(t, path, []byte("ok"))
	if r := Inspect(dir); r.LogBytes != 14 || r.Incomplete || r.LogLimit != 64<<20 {
		t.Fatal(r)
	}
}

func TestOversizeMigrationIsPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ErrorLog)
	legacy := filepath.Join(dir, Archive, ErrorLog+".legacy")
	if err := os.WriteFile(path, []byte("legacy"), 0600); err != nil {
		t.Fatal(err)
	}
	w := fixture(path)
	writeFixture(t, w, []byte("abcd"))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, []byte("abcd"))
	checkFile(t, legacy, []byte("legacy"))
	if r := Inspect(dir); r.LogBytes != 4 || r.LegacyBytes != 6 || r.Incomplete {
		t.Fatal(r)
	}
	if err := os.WriteFile(path, []byte("preserve me"), 0600); err != nil {
		t.Fatal(err)
	}
	w = fixture(path)
	defer w.Close()
	writeFixture(t, w, []byte("xx"))
	if !w.Failed() {
		t.Fatal("accepted archive collision")
	}
	checkFile(t, path, []byte("preserve me"))
	checkFile(t, legacy, []byte("legacy"))
}

func TestLowSpaceDrainRecoveryAndSymlinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, NormalLog)
	w := fixture(path)
	w.space = func(string) (uint64, bool) { return ReserveBytes - 1, true }
	writeFixture(t, w, []byte("skip"))
	if !w.Failed() {
		t.Fatal("unreported drop")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("wrote into reserve")
	}
	w.retry = time.Time{}
	w.space = func(string) (uint64, bool) { return WarnBytes, true }
	writeFixture(t, w, []byte("good"))
	if w.Failed() {
		t.Fatal("didn't recover")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	checkFile(t, path, []byte("good"))
	for _, v := range []struct {
		free              uint64
		ok, failed, alert bool
	}{
		{ReserveBytes - 1, true, false, true}, {WarnBytes - 1, true, false, true}, {WarnBytes, true, false, false}, {0, false, true, true}, {0, false, false, false},
	} {
		if (Warning(v.free, v.ok, v.failed) != "") != v.alert {
			t.Fatal(v)
		}
	}
	link := filepath.Join(dir, ErrorLog)
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	w = fixture(link)
	defer w.Close()
	writeFixture(t, w, []byte("never"))
	if !w.Failed() || !Inspect(dir).Incomplete {
		t.Fatal("symlink not rejected")
	}
	checkFile(t, path, []byte("good"))
}

func TestHistoryAndStorageOnlyCountManagedFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "history"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"app-audit.jsonl", "app-audit.jsonl.1", "alerts.json", "state.json", "integrations.json", "history/a.json", "history/ignored.log", "other", "traffic.recent.json", "traffic.json"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := Inspect(dir)
	if r.HistoryCount != 1 || r.HistoryBytes != 3 || r.StateBytes != 9 || r.AuditBytes != 6 || r.TrafficBytes != 6 || r.Incomplete {
		t.Fatal(r)
	}
}

func TestReserveRecheckedDuringBurstAndAfterRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, NormalLog)
	w := fixture(path)
	defer w.Close()
	remaining := ReserveBytes + 5
	w.space = func(string) (uint64, bool) { return remaining, true }
	writeFixture(t, w, []byte("abc"))
	remaining -= 3
	writeFixture(t, w, []byte("def"))
	if !w.Failed() {
		t.Fatal("burst consumed reserved space")
	}
	checkFile(t, path, []byte("abc"))
	w.retry = time.Time{}
	calls := 0
	w.space = func(string) (uint64, bool) {
		calls++
		if calls == 1 {
			return WarnBytes + 1, true
		}
		return ReserveBytes, true
	}
	writeFixture(t, w, []byte("def"))
	if calls != 2 || !w.Failed() {
		t.Fatal(calls, w.Failed())
	}
	checkFile(t, filepath.Join(dir, Archive, NormalLog+".1"), []byte("abcd"))
}

func TestStorageUnknownAndArchiveConflict(t *testing.T) {
	dir := t.TempDir()
	if r := Inspect(filepath.Join(dir, "absent")); !r.Incomplete || r.FreeBytes != nil {
		t.Fatal(r)
	}
	if err := os.Mkdir(filepath.Join(dir, Archive), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dir, Archive, ErrorLog+".legacy")
	if err := os.WriteFile(legacy, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, ErrorLog))
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(LogBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if r := Inspect(dir); !r.LegacyConflict || r.LegacyBytes != LogBytes+4 {
		t.Fatal(r)
	}
}

func TestServiceMetadataStorage(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"panel-account/owner.json", "panel-mfa/factors.json", "ssh-profiles/profiles.json", "ssh-profiles/master.key", "api-listener.disabled.json", "panel-https.pem", "api-tls/issuer.pem", "api-tls/account.pem", "api-tls/local.pem", "api-tls/public.pem"} {
		file := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if v := Inspect(dir); v.StateBytes != 70 {
		t.Fatal(v)
	}
	os.Remove(filepath.Join(dir, "panel-mfa", "factors.json"))
	os.Remove(filepath.Join(dir, "panel-mfa"))
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "factors.json"), []byte("ignored"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "panel-mfa")); err != nil {
		t.Skip("no symlinks")
	}
	if v := Inspect(dir); v.StateBytes != 63 || !v.Incomplete {
		t.Fatal("followed a symlink", v)
	}
}
