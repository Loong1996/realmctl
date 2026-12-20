package panel

import (
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"strings"
	"testing"

	"realmctl/internal/version"
)

func handler(password string, proxy *httputil.ReverseProxy) http.Handler {
	return handlerWithFactors(password, proxy, nil)
}

func TestPanelPassword(t *testing.T) {
	h := handler("secret-pass", nil)
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"token":"nope"}`))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatalf("bad password status %d", res.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(`{"token":"secret-pass"}`))
	res = httptest.NewRecorder()
	h.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatalf("good password status %d", res.Code)
	}
	if res.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal(res.Header().Get("X-Frame-Options"))
	}
	if res.Header().Get("Content-Security-Policy") != "frame-ancestors 'none'" {
		t.Fatal(res.Header().Get("Content-Security-Policy"))
	}
}

func TestPanelShowsVersion(t *testing.T) {
	old := version.Version
	version.Version = "v1.2.3"
	t.Cleanup(func() { version.Version = old })
	res := httptest.NewRecorder()
	handler("secret-pass", nil).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/", nil))
	if res.Code != http.StatusOK {
		t.Fatal(res.Code)
	}
	body := res.Body.String()
	if !strings.Contains(body, `const buildVersion = "v1.2.3";`) {
		t.Fatal("page missing version")
	}
	if !strings.Contains(body, `src="app.js"`) {
		t.Fatal("page missing app script")
	}
	res = httptest.NewRecorder()
	handler("secret-pass", nil).ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/app.js", nil))
	if !strings.Contains(res.Body.String(), `class: "ver"`) {
		t.Fatal("page missing version line")
	}
}

func TestLoginCooldownAndOrigin(t *testing.T) {
	h := handler("test-only", nil)
	check := func(addr, origin, body string, code int) {
		t.Helper()
		r := httptest.NewRequest("POST", "https://panel.example/api/login", strings.NewReader(body))
		r.RemoteAddr = addr
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body)
		}
		if code == 429 && w.Header().Get("Retry-After") != "60" {
			t.Fatal("missing cooldown")
		}
	}
	good := `{"token":"test-only"}`
	check("192.0.2.2:9181", "https://mismatch.example", good, 403)
	check("192.0.2.2:9181", "https://panel.example", good, 200)
	check("192.0.2.2:9181", "", good+strings.Repeat(" ", 2048), 401)
	for i := 0; i < 12; i++ {
		check("192.0.2.1:9181", "", `{"token":"wrong"}`, 401)
	}
	check("192.0.2.1:9182", "", good, 429)
	check("192.0.2.2:9181", "", good, 200)
}
func TestPanelHTMLOnlyRunsItsOwnScripts(t *testing.T) {
	h := handler("test-only", nil)
	prev := ""
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		policy := w.Header().Get("Content-Security-Policy")
		_, rest, ok := strings.Cut(policy, "'nonce-")
		token, _, found := strings.Cut(rest, "'")
		if !ok || !found || token == prev || !strings.Contains(w.Body.String(), `<script nonce="`+token+`">`) || !strings.Contains(policy, "frame-ancestors 'none'") {
			t.Fatal(policy)
		}
		prev = token
	}
}

func handlerWithFactors(password string, proxy *httputil.ReverseProxy, f *factors) http.Handler {
	return panelHandler(newPanelAuth(password, f, false), proxy)
}
