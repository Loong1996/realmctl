package supervise

import (
	"os"
	"path/filepath"
	"testing"
	"time"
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
