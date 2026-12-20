package supervise

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"realmctl/internal/storage"
)

func TestSupervisorStopsSleep(t *testing.T) {
	dir := t.TempDir()
	s := New()
	st := s.Reconcile(RunSpec{
		Bin:       "/bin/sleep",
		Args:      []string{"30"},
		Dir:       dir,
		LogPath:   filepath.Join(dir, "log"),
		Want:      true,
		Signature: "a",
	})
	if !st.Running {
		t.Fatal(st.Error)
	}
	done := make(chan RunStatus, 1)
	go func() {
		done <- s.Reconcile(RunSpec{Want: false})
	}()
	select {
	case stopped := <-done:
		if stopped.Running {
			t.Fatal("process still marked running")
		}
	case <-time.After(time.Second):
		t.Fatal("stop did not return")
	}
}

func TestRealmStreamsRemainSeparateWithoutRestart(t *testing.T) {
	dir := t.TempDir()
	s := New()
	defer s.Stop()
	spec := RunSpec{Bin: "/bin/sh", Dir: dir, LogPath: filepath.Join(dir, "realm.stderr.log"), Want: true, Signature: "log-test",
		Args: []string{"-c", `printf 'request' && printf 'diagnostic' >&2 && exec /bin/sleep 30`}}
	st := s.Reconcile(spec)
	if !st.Running {
		t.Fatal(st.Error)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		normal, _ := os.ReadFile(filepath.Join(dir, "realm.log"))
		diagnostic, _ := os.ReadFile(spec.LogPath)
		if string(normal) == "request" && string(diagnostic) == "diagnostic" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing output %q %q", normal, diagnostic)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if again := s.Reconcile(spec); s.LogFailed() || !again.Running || again.PID != st.PID {
		t.Fatal(again)
	}
}

func TestHoldAndStopCappedSingleWorker(t *testing.T) {
	dir := t.TempDir()
	s := New()
	defer s.Stop()
	spec := RunSpec{Bin: "/bin/sleep", Args: []string{"30"}, Dir: dir, Want: true, LogPath: filepath.Join(dir, "err"), Signature: "active"}
	active := s.Reconcile(spec)
	if !active.Running || len(active.PIDs) != 1 || active.PID <= 1 || active.Started != 1 {
		t.Fatal(active)
	}
	hold := s.Reconcile(RunSpec{Hold: true})
	if hold.PID != active.PID || s.StopPorts([]int{1000}) {
		t.Fatal("unexpected replacement or partial quota support")
	}
	if again := s.Reconcile(spec); again.Kept != 1 || again.PID != active.PID {
		t.Fatal(again)
	}
	if off := s.Reconcile(RunSpec{}); off.Stopped != 1 || off.Running {
		t.Fatal(off)
	}
}

func TestConfigDescriptorIsPrivateAndUnlinked(t *testing.T) {
	dir := t.TempDir()
	file, err := configFile(dir, "example")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err = os.Stat(file.Name()); !os.IsNotExist(err) {
		t.Fatal("temporary endpoint remains on disk")
	}
	var b [7]byte
	if n, err := file.Read(b[:]); err != nil || n != len(b) || string(b[:]) != "example" {
		t.Fatal(n, err)
	}
}

// Exercise the real aggregate cap without requiring a production data
// directory. The fast rotation unit tests use smaller files by default.
func TestSharedWorkerLogBudget(t *testing.T) {
	if os.Getenv("REALMCTL_TEST_SIZES") != "1" {
		t.Skip("set REALMCTL_TEST_SIZES=1 for a 96 MiB rotation stress test")
	}
	dir := t.TempDir()
	streams := []*sharedLog{
		{writer: storage.NewWriter(filepath.Join(dir, storage.NormalLog))},
		{writer: storage.NewWriter(filepath.Join(dir, storage.ErrorLog))},
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			data := bytes.Repeat([]byte{byte('a' + i)}, 128<<10)
			for j := 0; j < 48; j++ {
				for _, stream := range streams {
					n, err := stream.Write(data)
					if n != len(data) || err != nil {
						t.Error("write", err, n)
						return
					}
				}
			}
		}(i)
	}
	wg.Wait()
	for _, stream := range streams {
		stream.close()
		if stream.writer.Failed() {
			t.Fatal("unexpected write error")
		}
	}
	report := storage.Inspect(dir)
	if report.LogBytes != 64<<20 || report.LogBytes != report.LogLimit || report.Incomplete || report.LegacyBytes != 0 {
		t.Fatal(report)
	}
	files, err := os.ReadDir(filepath.Join(dir, storage.Archive))
	if err != nil || len(files) != 6 {
		t.Fatal(err, len(files))
	}
	t.Logf("8 workers, 96 MiB written, %d MiB retained, %d archives", report.LogBytes>>20, len(files))
}
