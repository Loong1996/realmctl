package supervise

import (
	"path/filepath"
	"testing"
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
	stopped := s.Reconcile(RunSpec{Want: false})
	if stopped.Running {
		t.Fatal("process still marked running")
	}
}
