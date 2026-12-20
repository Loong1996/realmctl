//go:build !unix

package paths

import (
	"fmt"
	"os"
	"time"
)

func Lock(dir string) (*os.File, error) {
	return nil, fmt.Errorf("realmctl 只在 unix 上锁数据目录")
}

func LockWithin(dir string, wait time.Duration) (*os.File, error) {
	return Lock(dir)
}

func LockProgram(string) (*os.File, error) { return nil, os.ErrInvalid }
