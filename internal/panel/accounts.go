package panel

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"realmctl/internal/access"
	"realmctl/internal/console"
	"realmctl/internal/integration"
	"realmctl/internal/store"
)

// A fixed password is only accepted by POST /api/login. Send a distinct
// short-lived bearer to the browser instead of storing the password in it.
type namedSession struct {
	revision string
	until    time.Time
}
type enrollment struct {
	secret string
	until  time.Time
}
type panelAuth struct {
	mu         sync.Mutex
	generation string
	temporary  string
	sessions   map[string]namedSession
	setups     map[string]enrollment
	factors    *factors
	attempts   access.Failures
	managed    bool
}

func newPanelAuth(password string, f *factors, managed bool) *panelAuth {
	a := &panelAuth{temporary: password, sessions: map[string]namedSession{}, setups: map[string]enrollment{}, factors: f, managed: managed}
	if f != nil {
		v, e := console.Account(f.dir)
		if e != nil || v.Enabled {
			a.temporary = ""
		}
		a.generation = v.Revision
	}
	return a
}
func confidential(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return net.ParseIP(host).IsLoopback()
}

func readForm(w http.ResponseWriter, r *http.Request, out any) bool {
	defer r.Body.Close()
	limit := int64(8192)
	if r.URL.Path == "/api/login" {
		limit = 2048
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	return dec.Decode(out) == nil && dec.Decode(new(any)) == io.EOF
}

func (a *panelAuth) valid(token string, v console.Owner) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if token == "" {
		return false
	}
	if !v.Enabled {
		return v.Revision == a.generation && integration.Equal(token, a.temporary)
	}
	record, ok := a.sessions[integration.Digest(token)]
	return ok && record.revision == v.Revision && time.Now().Before(record.until)
}
func (a *panelAuth) issue(token, revision string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for id, session := range a.sessions {
		if !now.Before(session.until) || session.revision != revision {
			delete(a.sessions, id)
		}
	}
	if len(a.sessions) >= 256 {
		return false
	}
	a.sessions[integration.Digest(token)] = namedSession{revision, now.Add(8 * time.Hour)}
	return true
}
func (a *panelAuth) logout(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, integration.Digest(token))
	delete(a.setups, integration.Digest(token))
}
func panelAuthError(w http.ResponseWriter, err error) {
	status := 400
	switch {
	case errors.Is(err, console.ErrBusy):
		status = 429
		w.Header().Set("Retry-After", "10")
	case errors.Is(err, console.ErrOwner):
		status = 503
	case errors.Is(err, console.ErrChanged):
		status = 412
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (a *panelAuth) signIn(w http.ResponseWriter, r *http.Request, user, password, otp string) {
	deny := func() { writeJSON(w, 401, map[string]string{"error": "登录凭据无效"}) }
	if a.factors == nil || !confidential(r) {
		writeJSON(w, 403, map[string]string{"error": "账号登录需要 HTTPS 或 SSH 本机转发"})
		return
	}
	v, valid, err := console.Authenticate(a.factors.dir, user, password)
	if err != nil {
		panelAuthError(w, err)
		return
	}
	if !valid {
		deny()
		return
	}
	token := integration.Secret("rcs_")
	if !a.factors.allow(w, r, token, otp, false, true) {
		return
	}
	current, e := console.Account(a.factors.dir)
	if e != nil || v != current {
		deny()
		return
	}
	if !a.issue(token, v.Revision) {
		panelAuthError(w, console.ErrBusy)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "session": token})
}

// These endpoints terminate on the panel, never the reverse proxy. Neither
// peer credentials nor an application grant can enroll or change a login.
func (a *panelAuth) settings(w http.ResponseWriter, r *http.Request, token string, personal bool) {
	if a.factors == nil || !confidential(r) {
		writeJSON(w, 403, map[string]string{"error": "请使用 HTTPS 或 SSH 本机转发配置登录"})
		return
	}
	dir := a.factors.dir
	id := "owner"
	if personal {
		id = a.factors.subject(token)
		if id == "" {
			writeJSON(w, 403, map[string]string{"error": "个人访问码已失效"})
			return
		}
	}
	v, err := console.Account(dir)
	if err != nil {
		panelAuthError(w, err)
		return
	}
	if !personal && !a.valid(token, v) {
		panelAuthError(w, console.ErrChanged)
		return
	}
	if r.Method == "GET" && r.URL.Path == "/api/panel/security" {
		on, err := HasFactor(dir, id)
		if err != nil {
			panelAuthError(w, err)
			return
		}
		if personal {
			v = console.Owner{}
		}
		writeJSON(w, 200, map[string]any{"account": v, "mfa": on, "owner": !personal, "managed": a.managed, "https": r.TLS != nil})
		return
	}
	if a.attempts.Blocked(r, 8) {
		panelAuthError(w, console.ErrBusy)
		return
	}
	if r.URL.Path == "/api/panel/account" && (r.Method == http.MethodPut || r.Method == http.MethodDelete) && !personal {
		var in struct {
			Username string `json:"username"`
			Password string `json:"password"`
			Current  string `json:"current_password"`
			Revision string `json:"revision"`
			Confirm  bool   `json:"confirm"`
		}
		if !readForm(w, r, &in) || !in.Confirm || in.Revision != v.Revision {
			panelAuthError(w, console.ErrChanged)
			return
		}
		if v.Enabled {
			current, ok, e := console.Authenticate(dir, v.Username, in.Current)
			if e != nil {
				panelAuthError(w, e)
				return
			}
			if !ok || current != v {
				a.attempts.Failed(r)
				writeJSON(w, 403, map[string]string{"error": "当前密码不正确"})
				return
			}
		}

		if r.Method == http.MethodDelete {
			if !v.Enabled || in.Username != "" || in.Password != "" {
				panelAuthError(w, console.ErrChanged)
				return
			}
			temporary, changeErr := a.temporaryLogin(dir, v.Revision)
			if changeErr != nil {
				panelAuthError(w, changeErr)
				return
			}
			writeJSON(w, 200, map[string]string{"temporary": temporary})
			return
		}
		_, err = console.ChangeOwner(dir, strings.TrimSpace(in.Username), in.Password, in.Revision, false)
		if err != nil {
			panelAuthError(w, err)
			return
		}
		if a.managed {
			_ = os.Remove(console.LoginFile)
		}
		a.logout(token)
		writeJSON(w, 200, map[string]bool{"ok": true, "login_required": true})
		return
	}
	if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/api/panel/mfa/") {
		writeJSON(w, 403, map[string]string{"error": "此账号没有操作权限"})
		return
	}
	var in struct {
		Code    string `json:"code"`
		Confirm bool   `json:"confirm"`
	}
	if !readForm(w, r, &in) || !in.Confirm {
		writeJSON(w, 400, map[string]string{"error": "请确认本次验证设置"})
		return
	}
	key := integration.Digest(token)
	switch r.URL.Path {
	case "/api/panel/mfa/start":
		on, e := HasFactor(dir, id)
		if e != nil || on {
			writeJSON(w, 409, map[string]string{"error": "无法重新绑定已启用的验证器"})
			return
		}
		secret, e := NewFactor()
		if e != nil {
			panelAuthError(w, console.ErrOwner)
			return
		}
		a.mu.Lock()
		for k, t := range a.setups {
			if time.Now().After(t.until) {
				delete(a.setups, k)
			}
		}
		if len(a.setups) >= 64 {
			a.mu.Unlock()
			panelAuthError(w, console.ErrBusy)
			return
		}
		a.setups[key] = enrollment{secret, time.Now().Add(5 * time.Minute)}
		a.mu.Unlock()
		writeJSON(w, 200, map[string]string{"secret": secret})
		return
	case "/api/panel/mfa/enable":
		a.mu.Lock()
		enroll := a.setups[key]
		a.mu.Unlock()
		if enroll.secret == "" || time.Now().After(enroll.until) {
			writeJSON(w, 409, map[string]string{"error": "绑定请求已失效，请重新开始"})
			return
		}
		err = SetFactor(dir, id, enroll.secret, in.Code)
	case "/api/panel/mfa/disable":
		err = disableWithCode(dir, id, in.Code)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		a.attempts.Failed(r)
		panelAuthError(w, err)
		return
	}
	if personal {
		a.logout(token)
	} else {
		// A session created before MFA enrollment must never revive on a
		// later removal of the factor.
		a.mu.Lock()
		clear(a.sessions)
		delete(a.setups, integration.Digest(token))
		a.mu.Unlock()
	}
	writeJSON(w, 200, map[string]bool{"ok": true, "login_required": true})
}

// Switching back to a per-process password always creates fresh entropy.
// Keep MFA intact. A managed panel must have a working local recovery path
// before we invalidate the fixed login.
func (a *panelAuth) temporaryLogin(dir, revision string) (string, error) {
	password, err := newPassword()
	if err != nil {
		return "", console.ErrOwner
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	current, err := console.Account(dir)
	if err != nil || !current.Enabled || current.Revision != revision {
		return "", console.ErrChanged
	}
	if a.managed && store.WritePrivate(console.LoginFile, []byte(password+"\n")) != nil {
		return "", console.ErrOwner
	}
	next, err := console.ChangeOwner(dir, "", "", revision, true)
	if err != nil {
		if a.managed {
			_ = os.Remove(console.LoginFile)
		}
		return "", err
	}
	a.generation, a.temporary = next.Revision, password
	clear(a.sessions)
	clear(a.setups)
	return password, nil
}
