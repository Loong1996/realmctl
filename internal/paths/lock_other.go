//go:build !unix

package paths

import (
	"fmt"
	"os"
)

func Lock(dir string) (*os.File, error) {
	return nil, fmt.Errorf("realmctl 只在 unix 上锁数据目录")
}
