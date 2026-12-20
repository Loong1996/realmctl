//go:build unix

package paths

import "testing"

func TestProgramDirectoryMutualExclusion(t *testing.T) {
	root := t.TempDir()
	first, e := LockProgram(root)
	if e != nil {
		t.Fatal(e)
	}
	defer first.Close()
	if extra, e := LockProgram(root); e == nil {
		extra.Close()
		t.Fatal("concurrent program replacement")
	}
	second, e := LockProgram(t.TempDir())
	if e != nil {
		t.Fatal("other installations cannot update independently", e)
	}
	second.Close()
	first.Close()
	after, e := LockProgram(root)
	if e != nil {
		t.Fatal("lock was not released", e)
	}
	after.Close()
}
