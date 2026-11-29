package panel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPanelPassword(t *testing.T) {
	h := handler("secret-pass", "transit", nil)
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
