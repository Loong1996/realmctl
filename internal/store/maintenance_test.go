package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

func TestReclaimLeavesIndexedSnapshotsAndUnrelatedBackups(t *testing.T) {
	dir := t.TempDir()
	state, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Update(func(st *model.State) error {
		st.Rules = []model.Rule{{Name: "active", ID: "active", ListenPort: 20443}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	row := state.Snapshot().History[0]
	archive := pathOf(dir, row.ID)
	when := time.Now()
	past := when.Add(-48 * time.Hour)
	if err := os.Chtimes(archive, past, past); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "workflows"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, data []byte, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	tmp := filepath.Join(dir, ".state.json-1234567")
	work := filepath.Join(dir, "workflows", ".catalog.json-1234567")
	fresh := filepath.Join(dir, "workflows", ".limits.json-4567")
	backup := filepath.Join(dir, ".state.json-original")
	mismatch := pathOf(dir, strings.Repeat("f", 36))
	orphan := model.Archive{VersionRecord: model.VersionRecord{ID: model.NewToken()}, Document: model.Export(state.Snapshot())}
	raw, _ := json.Marshal(orphan)
	candidate := pathOf(dir, orphan.ID)
	write(tmp, []byte("t"), past)
	write(work, []byte("w"), past)
	write(fresh, []byte("active"), when)
	write(backup, raw, past)
	write(candidate, raw, past)
	write(mismatch, raw, past)
	link := filepath.Join(dir, ".alerts.json-1234")
	if err := os.Symlink(backup, link); err != nil {
		t.Skip(err)
	}
	if total := storage.Inspect(dir).CacheBytes; total != 8 {
		t.Fatal(total)
	}
	removed, err := state.Reclaim(when)
	if err != nil || removed != int64(len(raw)+2) {
		t.Fatal(err, removed)
	}
	for _, file := range []string{state.Path(), archive, backup, link, mismatch, fresh} {
		if _, err := os.Lstat(file); err != nil {
			t.Fatal("removed active file", file, err)
		}
	}
	for _, file := range []string{candidate, tmp, work} {
		if _, err := os.Lstat(file); !os.IsNotExist(err) {
			t.Fatal("retained temporary file", file, err)
		}
	}
}

func TestReclaimOnlyStaleCertificateStaging(t *testing.T) {
	dir := t.TempDir()
	state, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	certDir := filepath.Join(dir, "api-tls")
	if err = os.Mkdir(certDir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, name := range []string{"issuer.pem", "account.pem", "public.pem", "local.pem", ".issuer.pem-backup", ".account.pem-1234", ".local.pem-9876"} {
		dest := filepath.Join(certDir, name)
		if err = os.WriteFile(dest, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		if name != ".local.pem-9876" {
			before := now.Add(-48 * time.Hour)
			if err = os.Chtimes(dest, before, before); err != nil {
				t.Fatal(err)
			}
		}
	}
	if r := storage.Inspect(dir); r.CacheBytes != 14 {
		t.Fatal(r.CacheBytes)
	}
	if n, err := state.Reclaim(now); n != 7 || err != nil {
		t.Fatal(n, err)
	}
	if r := storage.Inspect(dir); r.CacheBytes != 7 {
		t.Fatal(r.CacheBytes)
	}
	if entries, err := os.ReadDir(certDir); err != nil || len(entries) != 6 {
		t.Fatal("removed authoritative key or backup", err)
	}
	if _, err = os.Stat(filepath.Join(certDir, ".account.pem-1234")); !os.IsNotExist(err) {
		t.Fatal("left stale file", err)
	}
}
