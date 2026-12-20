package panel

import (
	"encoding/base32"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTOTPAndPersistentSingleUse(t *testing.T) {
	key := []byte("12345678901234567890")
	if got := totp(key, 59/30); got != "287082" {
		t.Fatal("RFC 6238 truncated vector mismatch")
	}
	encoded := base32.StdEncoding.EncodeToString(key)
	dir := t.TempDir()
	now := time.Now().Unix() / 30
	if err := SetFactor(dir, "owner", encoded, totp(key, now-1)); err != nil {
		t.Fatal(err)
	}
	makePanel := func() http.Handler { return handlerWithFactors("password", nil, newFactors(dir)) }
	call := func(h http.Handler, path, otp string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "https://panel.example/api/"+path, strings.NewReader(`{"token":"password","otp":"`+otp+`"}`))
		if path != "login" {
			req.Header.Set("Authorization", "Bearer password")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		if strings.Contains(r.Body.String(), encoded) {
			t.Fatal("secret returned")
		}
		return r
	}
	h := makePanel()
	if r := call(h, "login", "", nil); r.Code != 401 || !strings.Contains(r.Body.String(), "otp_required") {
		t.Fatal("missing challenge")
	}
	if r := call(h, "work/review", "", nil); r.Code != 401 {
		t.Fatal("bypassed login")
	}
	code := totp(key, now)
	r := call(h, "login", code, nil)
	cookies := r.Result().Cookies()
	if r.Code != 200 || len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatal("proof missing")
	}
	if x := call(makePanel(), "login", code, nil); x.Code != 401 {
		t.Fatal("accepted repeated code after restart")
	}
	if x := call(h, "logout", "", cookies[0]); x.Code != 200 {
		t.Fatal("logout failed")
	}
	if x := call(h, "work/review", "", cookies[0]); x.Code != 401 {
		t.Fatal("cookie remained valid")
	}
}
