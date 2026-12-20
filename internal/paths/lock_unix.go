//go:build unix

package paths

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

func Lock(dir string) (*os.File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("已有一个 realmctl 在使用这个数据目录")
	}
	return f, nil
}

func LockWithin(dir string, wait time.Duration) (*os.File, error) {
	deadline := time.Now().Add(wait)
	var err error
	for {
		var f *os.File
		f, err = Lock(dir)
		if err == nil {
			return f, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// LockProgram matches the one-click installer's flock on the executable
// directory itself, independently of the long-lived data directory lock.
func LockProgram(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
