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
}
