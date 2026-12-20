package panel

import (
	"bytes"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/console"
)

func TestNamedOwnerAuthenticationAndRevocation(t *testing.T) {
	dir := t.TempDir()
	const init = "temporary-fixture"
	const old = "  original secret - 11 "
	const updated = "new fixture password 12"
	newHandler := func() http.Handler { return handlerWithFactors(init, nil, newFactors(dir)) }
	h := newHandler()
	call := func(method, path, token string, payload any, want int) map[string]any {
		t.Helper()
		b, _ := json.Marshal(payload)
		req := httptest.NewRequest(method, "https://localhost/api/"+path, bytes.NewReader(b))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("expected %d, got %d (%s)", want, w.Code, path)
		}
		for _, forbidden := range []string{old, updated, "argon2id", "salt", "hash"} {
			if strings.Contains(w.Body.String(), forbidden) {
				t.Fatal("sensitive login field exposed")
			}
		}
		var result map[string]any
		if json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("bad response")
		}
		return result
	}
	set := func(token, prev, password string, want int) {
		o, _ := console.Account(dir)
		call("PUT", "panel/account", token, map[string]any{"username": "ops", "password": password, "current_password": prev, "confirm": true, "revision": o.Revision}, want)
	}
	login := func(user, pw string, status int) string {
		data := call("POST", "login", "", map[string]string{"username": user, "token": pw}, status)
		if status != 200 {
			return ""
		}
		token, _ := data["session"].(string)
		if !strings.HasPrefix(token, "rcs_") {
			t.Fatal("named login needs an opaque session")
		}
		return token
	}
	set(init, "", "weak", 400)
	set(init, "", old, 200)
	call("GET", "panel/security", init, nil, 401)
	call("GET", "panel/security", old, nil, 401)
	login("", init, 401)
	login("other", old, 401)
	login("ops", strings.TrimSpace(old), 401)
	token := login("ops", old, 200)
	call("GET", "panel/security", token, nil, 200)
	h = newHandler()
	call("GET", "panel/security", token, nil, 401)
	token = login("ops", old, 200)
	set(token, "wrong-password", updated, 403)
	set(token, old, updated, 200)
	call("GET", "panel/security", token, nil, 401)
	login("ops", old, 401)
	token = login("ops", updated, 200)
	call("POST", "logout", token, nil, 200)
	call("GET", "panel/security", token, nil, 401)
	path := filepath.Join(dir, "panel-account", "owner.json")
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte(updated)) || !bytes.Contains(raw, []byte("argon2id")) {
		t.Fatal("unsafe verifier")
	}

	token = login("ops", updated, 200)
	v, _ := console.Account(dir)
	change := map[string]any{"confirm": true, "revision": v.Revision, "current_password": "wrong"}
	call("DELETE", "panel/account", token, change, 403)
	change["current_password"] = updated
	temp, _ := call("DELETE", "panel/account", token, change, 200)["temporary"].(string)
	if len(temp) != 32 || temp == init {
		t.Fatal("temporary login was not rotated")
	}
	call("GET", "panel/security", init, nil, 401)
	call("GET", "panel/security", token, nil, 401)
	call("GET", "panel/security", temp, nil, 200)
	set(temp, "", updated, 200)
	call("GET", "panel/security", temp, nil, 401)
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	call("GET", "panel/security", init, nil, 503)
}

func TestOwnerSettingsRequireProtectedTransportAndTOTP(t *testing.T) {
	dir := t.TempDir()
	h := handlerWithFactors("test-ephemeral", nil, newFactors(dir))
	const setup = "/api/panel/mfa/start"
	ask := func(scheme, path, token, code string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"confirm": true, "code": code})
		r := httptest.NewRequest("POST", scheme+"://example.org"+path, bytes.NewReader(b))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{setup, "/api/services/api", "/api/ssh/hosts", "/api/ssh/fingerprint", "/api/ssh/test", "/api/ssh/jobs"} {
		if w := ask("http", path, "test-ephemeral", ""); w.Code != 403 {
			t.Fatal("unprotected HTTP", path, w.Code)
		}
	}
	result := ask("https", setup, "test-ephemeral", "")
	var resp struct{ Secret string }
	if json.Unmarshal(result.Body.Bytes(), &resp) != nil || resp.Secret == "" || result.Code != 200 {
		t.Fatal("failed enrollment start")
	}
	b, err := base32.StdEncoding.DecodeString(resp.Secret)
	if err != nil {
		t.Fatal(err)
	}
	code := totp(b, time.Now().Unix()/30-1)
	if w := ask("https", "/api/panel/mfa/enable", "test-ephemeral", "invalid"); w.Code != 400 {
		t.Fatal("invalid code accepted")
	}
	if w := ask("https", "/api/panel/mfa/enable", "test-ephemeral", code); w.Code != 200 {
		t.Fatal("enrollment failed", w.Code)
	}
	if w := ask("https", setup, "test-ephemeral", ""); w.Code != 401 {
		t.Fatal("stale session remained usable")
	}
	if disableWithCode(dir, "owner", code) == nil {
		t.Fatal("replayed OTP disabled factor")
	}
	if err := disableWithCode(dir, "owner", totp(b, time.Now().Unix()/30)); err != nil {
		t.Fatal(err)
	}
}
