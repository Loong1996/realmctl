package panel

import (
	"net/http"
	"net/url"
	"strings"

	"realmctl/internal/access"
)

// Only the login endpoint uses this wrapper. An existing authenticated
// session and long-running event streams keep working during a cooldown.
type loginResponse struct {
	http.ResponseWriter
	request  *http.Request
	failures *access.Failures
}

func (w *loginResponse) WriteHeader(code int) {
	if code == http.StatusUnauthorized {
		w.failures.Failed(w.request)
	}
	w.ResponseWriter.WriteHeader(code)
}

func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		return false
	}
	values := r.Header.Values("Origin")
	if len(values) == 0 {
		return true
	}
	if len(values) != 1 {
		return false
	}
	u, err := url.Parse(values[0])
	return err == nil && u.User == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host) &&
		(u.Scheme == "https" || u.Scheme == "http" && r.TLS == nil) && u.Path == "" && u.RawQuery == "" && u.Fragment == ""
}
