package web

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"net/http"
	"path"
	"strings"

	"realmctl/internal/version"
)

//go:embed index.html *.css *.js *.svg *.webp openapi.yaml
var site embed.FS

func File(name string) ([]byte, error) {
	return site.ReadFile(name)
}

var contentTypes = map[string]string{
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".svg":  "image/svg+xml",
	".webp": "image/webp",
	".yaml": "application/yaml",
}

// Serve serves the same embedded UI on the temporary panel and the local API.
// Only files in site can be read, never files in the data or working directory.
func Serve(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	var body []byte
	var err error
	typ := contentTypes[path.Ext(name)]
	switch name {
	case "", "index.html":
		typ = "text/html; charset=utf-8"
		body, err = IndexHTML(version.Current())
		var nonce [18]byte
		if _, e := rand.Read(nonce[:]); e != nil {
			http.Error(w, "无法准备面板", http.StatusInternalServerError)
			return
		}
		token := base64.RawStdEncoding.EncodeToString(nonce[:])
		body = bytes.Replace(body, []byte("<script>"), []byte(`<script nonce="`+token+`">`), 1)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'nonce-"+token+"'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		w.Header().Set("Referrer-Policy", "no-referrer")
	case "favicon.ico":
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		body, err = File(name)
	}
	if err != nil || typ == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}
