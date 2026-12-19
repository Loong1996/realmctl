// Package storage manages only realmctl's own fixed file names. A custom
// Realm executable can still write files of its own outside these streams.
package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"
)

const (
	LogBytes     int64  = 8 << 20
	Backups             = 3
	Archive             = "log-archive"
	NormalLog           = "realm.log"
	ErrorLog            = "realm.stderr.log"
	WarnBytes    uint64 = 512 << 20
	ReserveBytes uint64 = 64 << 20
)

// Writer is owned by a single os/exec copy goroutine. If the filesystem is
// full we must still drain the child's pipe, or forwarding could stall.
type Writer struct {
	path                     string
	limit                    int64
	file                     *os.File
	size                     int64
	retry, check, checkSpace time.Time
	failed                   atomic.Bool
	space                    func(string) (uint64, bool)
}

func NewWriter(path string) *Writer {
	return &Writer{path: path, limit: LogBytes, space: Free}
}
func (l *Writer) Failed() bool { return l.failed.Load() }

func (l *Writer) Close() error {
	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *Writer) archiveDir() (string, error) {
	dir := filepath.Join(filepath.Dir(l.path), Archive)
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !st.IsDir() || st.Mode().Perm()&0022 != 0 {
		return "", errors.New("unsafe log archive directory")
	}
	return filepath.Join(dir, filepath.Base(l.path)), nil
}

func (l *Writer) rotate() error {
	if err := l.Close(); err != nil {
		return err
	}
	base, err := l.archiveDir()
	if err != nil {
		return err
	}
	for i := Backups; i > 1; i-- {
		src := fmt.Sprintf("%s.%d", base, i-1)
		dst := fmt.Sprintf("%s.%d", base, i)
		if err := os.Rename(src, dst); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return os.Rename(l.path, base+".1")
}
func (l *Writer) open() error {
	if st, err := os.Lstat(l.path); err == nil {
		if !st.Mode().IsRegular() {
			return errors.New("log must be a regular file")
		}
		// Preserve an oversized pre-upgrade log separately. Do not silently
		// replace an earlier legacy archive or create unlimited backups.
		if st.Size() > l.limit {
			base, err := l.archiveDir()
			if err != nil {
				return err
			}
			if _, err = os.Lstat(base + ".legacy"); !os.IsNotExist(err) {
				return errors.New("existing legacy log")
			}
			if err = os.Rename(l.path, base+".legacy"); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := openRegular(l.path)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("unexpected log type")
	}
	if err == nil && info.Mode().Perm() != 0600 {
		err = f.Chmod(0600)
	}
	if err != nil {
		_ = f.Close()
		return err
	}
	l.file = f
	l.size = info.Size()
	return nil
}
func (l *Writer) write(p []byte, now time.Time) error {
	if !now.Before(l.check) {
		// Reopen after external rotation or deletion, and respect truncation.
		if l.file != nil {
			current, statErr := os.Lstat(l.path)
			opened, err := l.file.Stat()
			if statErr != nil || err != nil || !os.SameFile(current, opened) {
				_ = l.Close()
			} else {
				l.size = opened.Size()
			}
		}
		l.check = now.Add(time.Second)
	}
	for len(p) > 0 {
		// Recheck per write near the reserve and again after each rotation.
		// A large burst must not use the previous second's free-space estimate.
		if !now.Before(l.checkSpace) {
			free, ok := l.space(filepath.Dir(l.path))
			if ok && (free <= ReserveBytes || free-ReserveBytes < uint64(len(p))) {
				return errors.New("disk reserve reached")
			}
			if !ok || free >= WarnBytes {
				l.checkSpace = now.Add(time.Second)
			}
		}
		if l.file == nil {
			if err := l.open(); err != nil {
				return err
			}
		}
		if l.size >= l.limit {
			l.checkSpace = time.Time{}
			if err := l.rotate(); err != nil {
				return err
			}
			continue
		}
		size := min(int64(len(p)), l.limit-l.size)
		n, err := l.file.Write(p[:size])
		l.size += int64(n)
		if err != nil {
			return err
		}
		p = p[n:]
	}
	return nil
}
func (l *Writer) Write(p []byte) (int, error) {
	now := time.Now()
	if now.Before(l.retry) {
		return len(p), nil
	}
	if err := l.write(p, now); err != nil {
		_ = l.Close()
		l.failed.Store(true)
		l.retry = now.Add(5 * time.Second)
	} else {
		l.failed.Store(false)
	}
	return len(p), nil
}
