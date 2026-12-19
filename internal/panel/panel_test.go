package panel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"realmctl/internal/version"
)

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
