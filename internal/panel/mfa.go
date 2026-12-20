package panel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // RFC 6238 interoperability with common authenticator apps.
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/paths"
	"realmctl/internal/store"
)

const factorCookie = "realmctl_panel_factor"

type Factor struct {
	Secret string `json:"secret"`
	Last   int64  `json:"last"`
}
type grantProof struct {
	binding string
	expiry  time.Time
}
type factors struct {
	dir    string
	mu     sync.Mutex
	proofs map[string]grantProof
}

func newFactors(dir string) *factors {
	if dir == "" {
		return nil
	}
	return &factors{dir: dir, proofs: map[string]grantProof{}}
}
func factorFolder(dir string) string { return filepath.Join(dir, "panel-mfa") }
func factorPath(dir string) string   { return filepath.Join(factorFolder(dir), "factors.json") }
func factorRecords(dir string) (map[string]Factor, error) {
	out := map[string]Factor{}
	path := factorPath(dir)
	fi, err := os.Lstat(factorFolder(dir))
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return nil, errors.New("无法读取面板验证设置")
	}
	fi, err = os.Lstat(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 65536 || fi.Mode().Perm()&0077 != 0 {
		return nil, errors.New("面板验证设置的权限或文件无效")
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &out) != nil || out == nil {
		return nil, errors.New("无法读取面板验证设置")
	}
	for id, v := range out {
		key, err := base32.StdEncoding.DecodeString(v.Secret)
		if id == "" || len(key) != 20 || err != nil {
			return nil, errors.New("面板验证设置格式错误")
		}
	}
	return out, nil
}
func writeFactors(dir string, items map[string]Factor) error {
	if len(items) > 257 {
		return errors.New("验证账号过多，请先清除停用账号")
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return store.WritePrivate(factorPath(dir), raw)
}

// TOTP uses a 30-second counter, six decimal digits and a one-step drift
// allowance. A counter may only be consumed once, including after restart.
func totp(key []byte, counter int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(counter))
	hash := hmac.New(sha1.New, key)
	hash.Write(msg[:])
	sum := hash.Sum(nil)
	offset := sum[len(sum)-1] & 15
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1000000)
}
func accepted(f Factor, code string, now time.Time) (int64, bool) {
	key, e := base32.StdEncoding.DecodeString(f.Secret)
	if e != nil || len(key) != 20 || len(code) != 6 {
		return 0, false
	}
	n := now.Unix() / 30
	for _, counter := range []int64{n, n - 1, n + 1} {
		if counter > f.Last && subtle.ConstantTimeCompare([]byte(totp(key, counter)), []byte(code)) == 1 {
			return counter, true
		}
	}
	return 0, false
}
func NewFactor() (string, error) {
	var key [20]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	return base32.StdEncoding.EncodeToString(key[:]), nil
}
func SetFactor(dir, id, secret, code string) error {
	if _, e := factorRecords(dir); e != nil {
		return e
	}
	lock, e := paths.Lock(factorFolder(dir))
	if e != nil {
		return e
	}
	defer lock.Close()
	items, e := factorRecords(dir)
	if e != nil {
		return e
	}
	if secret == "" {
		delete(items, id)
		return writeFactors(dir, items)
	}
	if _, ok := items[id]; ok {
		return errors.New("此账号已启用动态验证码，请先在本机停用后重新绑定")
	}
	f := Factor{Secret: secret}
	n, ok := accepted(f, code, time.Now())
	if !ok {
		return errors.New("验证码有误或时钟不一致")
	}
	f.Last = n
	items[id] = f
	return writeFactors(dir, items)
}
func HasFactor(dir, id string) (bool, error) {
	items, e := factorRecords(dir)
	_, on := items[id]
	return on, e
}
func (f *factors) subject(secret string) string {
	st, err := readState(f.dir)
	if err != nil {
		return ""
	}
	hash := integration.Digest(secret)
	for _, u := range st.Operators {
		if integration.Equal(u.Hash, hash) {
			return u.ID
		}
	}
	return ""
}

func disableWithCode(dir, id, code string) error {
	if _, err := factorRecords(dir); err != nil {
		return err
	}
	l, err := paths.Lock(factorFolder(dir))
	if err != nil {
		return errors.New("暂时无法修改动态验证码，请稍后再试")
	}
	defer l.Close()
	rows, err := factorRecords(dir)
	if err != nil {
		return err
	}
	if _, ok := accepted(rows[id], code, time.Now()); !ok {
		return errors.New("请输入一枚尚未使用的动态验证码")
	}
	delete(rows, id)
	return writeFactors(dir, rows)
}

func (f *factors) allow(w http.ResponseWriter, r *http.Request, password, code string, personal, login bool) bool {
	if f == nil {
		return true
	}
	list, err := factorRecords(f.dir)
	if err != nil {
		writeJSON(w, 503, map[string]string{"error": "面板验证设置不可用，请联系本机管理员"})
		return false
	}
	if len(list) == 0 {
		return true
	}
	id := "owner"
	if personal {
		id = f.subject(password)
		if id == "" {
			writeJSON(w, 401, map[string]string{"error": "登录凭据无效"})
			return false
		}
	}
	item, on := list[id]
	if !on {
		return true
	}
	// The proof cookie is insufficient alone: every request must also
	// carry the original panel password or revocable operator key.
	binding := integration.Digest(id + "\x00" + password + "\x00" + item.Secret)
	now := time.Now()
	f.mu.Lock()
	defer f.mu.Unlock()
	if cookie, e := r.Cookie(factorCookie); e == nil {
		hash := integration.Digest(cookie.Value)
		p, valid := f.proofs[hash]
		if valid && now.Before(p.expiry) && integration.Equal(binding, p.binding) {
			if r.URL.Path == "/api/logout" && r.Method == "POST" {
				delete(f.proofs, hash)
				http.SetCookie(w, &http.Cookie{Name: factorCookie, Path: "/api/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
				writeJSON(w, 200, map[string]bool{"ok": true})
				return false
			}
			if !login {
				return true
			}
		}
	}
	if login && code != "" {
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.TLS == nil && !net.ParseIP(remote).IsLoopback() {
			writeJSON(w, 403, map[string]string{"error": "请使用 HTTPS 或 SSH 本机转发"})
			return false
		}
		lock, e := paths.Lock(factorFolder(f.dir))
		if e == nil {
			defer lock.Close()
			current, e := factorRecords(f.dir)
			if e == nil && integration.Equal(item.Secret, current[id].Secret) {
				if n, ok := accepted(current[id], code, now); ok {
					item.Last = n
					current[id] = item
					for key, p := range f.proofs {
						if !p.expiry.After(now) {
							delete(f.proofs, key)
						}
					}
					if len(f.proofs) >= 512 || writeFactors(f.dir, current) != nil {
						writeJSON(w, 503, map[string]string{"error": "暂时无法建立会话"})
						return false
					}
					proof := integration.Secret("mfa_")
					f.proofs[integration.Digest(proof)] = grantProof{binding, now.Add(8 * time.Hour)}
					http.SetCookie(w, &http.Cookie{Name: factorCookie, Value: proof, Path: "/api/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode})
					return true
				}
			}
		}
	}
	if login {
		writeJSON(w, 401, map[string]any{"otp_required": true, "error": "请输入新的 6 位动态验证码"})
	} else {
		writeJSON(w, 401, map[string]string{"error": "请重新完成面板验证"})
	}
	return false
}
