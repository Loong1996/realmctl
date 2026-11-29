package supervise

import (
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
