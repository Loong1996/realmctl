package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedAssets(t *testing.T) {
	for name, typ := range map[string]string{
		"/": "text/html", "/index.html": "text/html", "/app.js": "text/javascript",
		"/traffic.css": "text/css", "/traffic.js": "text/javascript", "/quota.js": "text/javascript", "/doctor.js": "text/javascript",
		"/page.css": "text/css", "/mark.svg": "image/svg+xml", "/tide.webp": "image/webp",
		"/tide-night.webp": "image/webp", "/openapi.yaml": "application/yaml", "/integrations.js": "text/javascript", "/integrations.css": "text/css", "/assets-missing.js": "", "/state.json": "", "/embed.go": "",
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			Serve(rec, httptest.NewRequest(http.MethodGet, name, nil))
			if typ == "" {
				if rec.Code != http.StatusNotFound {
					t.Fatal(rec.Code)
				}
				return
			}
			if rec.Code != http.StatusOK || rec.Body.Len() == 0 || !strings.HasPrefix(rec.Header().Get("Content-Type"), typ) {
				t.Fatalf("status %d, type %s, bytes %d", rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
			}
			if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(rec.Header())
			}
		})
	}
}

func TestBuildVersionIsQuoted(t *testing.T) {
	body, err := IndexHTML("v1</script>\"")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(body, []byte("__REALMCTL_VERSION__")) || bytes.Contains(body, []byte("v1</script>")) {
		t.Fatal("version was not escaped as a JavaScript string")
	}
}
