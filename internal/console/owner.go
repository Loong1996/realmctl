// Package console stores local service settings. Nothing here belongs in a
// rule export, a linked server response or the third-party API.
package console

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"realmctl/internal/paths"
	"realmctl/internal/store"
)

var (
	ErrOwner     = errors.New("面板账号配置不可用，请检查本机文件及权限")
	ErrChanged   = errors.New("设置已经改变，请刷新后重试")
	ErrBusy      = errors.New("登录尝试过于频繁，请稍后再试")
	passwordWork = make(chan struct{}, 2)
)

// Owner is safe to display to the local owner. The random generation is
// replaced even for a reset to the same password.
type Owner struct {
	Username string `json:"username"`
	Revision string `json:"revision"`
	Enabled  bool   `json:"enabled"`
}
type verifier struct {
	Owner
	Salt      []byte `json:"salt,omitempty"`
	Hash      []byte `json:"hash,omitempty"`
	Algorithm string `json:"algorithm,omitempty"`
}

const LoginFile = "/run/realmctl-panel/login"
const algorithm = "argon2id-v19-m32768-t3-p1"

func ownerDir(dir string) string { return filepath.Join(dir, "panel-account") }

func loadVerifier(dir string) (verifier, error) {
	var v verifier
	if dir == "" {
		return v, ErrOwner
	}
	root := ownerDir(dir)
	fi, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return v, nil
	}
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return v, ErrOwner
	}
	p := filepath.Join(root, "owner.json")
	fi, err = os.Lstat(p)
	if os.IsNotExist(err) {
		return v, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > 4096 {
		return v, ErrOwner
	}
	raw, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(raw, &v) != nil || len(v.Revision) != 32 {
		return verifier{}, ErrOwner
	}
	if v.Enabled {
		if !validUser(v.Username) || len(v.Salt) != 16 || len(v.Hash) != 32 || v.Algorithm != algorithm {
			return verifier{}, ErrOwner
		}
	} else if v.Username != "" || len(v.Salt) > 0 || len(v.Hash) > 0 || v.Algorithm != "" {
		return verifier{}, ErrOwner
	}
	return v, nil
}

func validUser(s string) bool {
	return s != "" && len([]rune(s)) <= 48 && utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("_.-@", r)
	}) < 0
}
func hashPassword(value string, salt []byte) ([]byte, error) {
	select {
	case passwordWork <- struct{}{}:
		defer func() { <-passwordWork }()
	default:
		return nil, ErrBusy
	}
	data := []byte(value)
	defer clear(data)
	return argon2.IDKey(data, salt, 3, 32*1024, 1, 32), nil
}
func Account(dir string) (Owner, error) {
	v, err := loadVerifier(dir)
	return v.Owner, err
}
func Authenticate(dir, username, password string) (Owner, bool, error) {
	v, err := loadVerifier(dir)
	if err != nil || !v.Enabled || len(password) > 1024 {
		return Owner{}, false, err
	}
	h, err := hashPassword(password, v.Salt)
	if err != nil {
		return Owner{}, false, err
	}
	defer clear(h)
	valid := subtle.ConstantTimeCompare(h, v.Hash) == 1 && username == v.Username
	return v.Owner, valid, nil
}

// ChangeOwner is a CAS shared by the running panel and trusted local CLI.
// No code path accepts a hash or algorithm choice from a browser.
func ChangeOwner(dir, username, password, revision string, disable bool) (Owner, error) {
	var v verifier
	if dir == "" {
		return Owner{}, ErrOwner
	}
	if !disable {
		if !validUser(username) {
			return Owner{}, errors.New("账号须为 1 至 48 位文字、数字或 _ . - @")
		}
		if utf8.RuneCountInString(password) < 12 || len(password) > 1024 || !utf8.ValidString(password) || strings.TrimSpace(password) == "" || strings.ContainsAny(password, "\r\n\x00") {
			return Owner{}, errors.New("密码至少 12 个字符、最多 1024 字节，不能全为空白或包含换行")
		}
		v.Enabled, v.Username, v.Algorithm = true, username, algorithm
		v.Salt = make([]byte, 16)
		rand.Read(v.Salt)
		hash, err := hashPassword(password, v.Salt)
		if err != nil {
			return Owner{}, err
		}
		v.Hash = hash
	}
	b := make([]byte, 16)
	rand.Read(b)
	v.Revision = hex.EncodeToString(b)
	if _, err := loadVerifier(dir); err != nil {
		return Owner{}, err
	}
	l, err := paths.LockWithin(ownerDir(dir), 2*time.Second)
	if err != nil {
		return Owner{}, ErrOwner
	}
	defer l.Close()
	current, err := Account(dir)
	if err != nil {
		return Owner{}, err
	}
	if current.Revision != revision {
		return Owner{}, ErrChanged
	}
	if disable && !current.Enabled {
		return Owner{}, errors.New("当前未启用固定账号")
	}
	raw, _ := json.Marshal(v)
	if store.WritePrivate(filepath.Join(ownerDir(dir), "owner.json"), raw) != nil {
		return Owner{}, ErrOwner
	}
	return v.Owner, nil
}
