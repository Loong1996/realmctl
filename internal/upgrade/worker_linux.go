package upgrade

import (
	"os"
	"syscall"
)

func privateRoot(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode().Perm() == 0700 && info.Sys().(*syscall.Stat_t).Uid == 0
}
