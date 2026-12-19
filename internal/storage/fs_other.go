//go:build !linux && !darwin

package storage

import "os"

func openRegular(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
}
func Free(string) (uint64, bool) { return 0, false }
