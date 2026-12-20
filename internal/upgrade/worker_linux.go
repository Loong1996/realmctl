package upgrade

import (
	"os"
	"path/filepath"
	"syscall"
)

func privateRoot(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode().Perm() == 0700 && info.Sys().(*syscall.Stat_t).Uid == 0
}

func trusted(info os.FileInfo) bool {
	return info.Sys().(*syscall.Stat_t).Uid == 0 && info.Mode().Perm()&0022 == 0 && info.Mode()&(os.ModeSetuid|os.ModeSetgid) == 0
}
func trustedDirectory(path string) bool {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return false
	}
	for {
		info, err := os.Lstat(path)
		if err != nil || !info.IsDir() || !trusted(info) {
			return false
		}
		if path == "/" {
			return true
		}
		path = filepath.Dir(path)
	}
}
func trustedFile(path string, executable bool) bool {
	if !safeDirectory(path) || !trustedDirectory(filepath.Dir(path)) {
		return false
	}
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular() && trusted(st) && (!executable || st.Mode().Perm()&0100 != 0)
}
