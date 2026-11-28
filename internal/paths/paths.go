package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

func ExePath() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return p, nil
	}
	return resolved, nil
}

func ExeDir() (string, error) {
	p, err := ExePath()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}

func DefaultDataDir() (string, error) {
	if v := os.Getenv("REALMCTL_DATA"); v != "" {
		return filepath.Abs(v)
	}
	dir, err := ExeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "data"), nil
}

func ResolveDataDir(flag string) (string, error) {
	if flag != "" {
		return filepath.Abs(flag)
	}
	return DefaultDataDir()
}

func DefaultRealmPath() (string, error) {
	dir, err := ExeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "realm"), nil
}

func ResolveRealm(exeDir, configured string) string {
	if configured != "" {
		return configured
	}
	return filepath.Join(exeDir, "realm")
}

func SamePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return a == b
	}
	return aa == bb
}

func ExecutableOr(fallback string) string {
	p, err := ExePath()
	if err != nil || p == "" {
		return fallback
	}
	return p
}

func DataIsDefault(dataDir string) bool {
	def, err := defaultBesideExe()
	if err != nil {
		return false
	}
	return SamePath(dataDir, def)
}

func defaultBesideExe() (string, error) {
	dir, err := ExeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "data"), nil
}

func MustData(flag string) (string, error) {
	dir, err := ResolveDataDir(flag)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("创建数据目录：%w", err)
	}
	return dir, nil
}
