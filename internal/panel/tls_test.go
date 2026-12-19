package panel

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanelTLSAndOperatorForwarding(t *testing.T) {
	dir := t.TempDir()
	opts := Options{HTTPS: true, Name: "panel.example.org"}
	config, err := opts.secure(dir, "127.0.0.1:8686")
	if err != nil {
		t.Fatal(err)
	}
	again, err := opts.certificate(dir, "127.0.0.1:8686")
	if err != nil || !bytes.Equal(again.Certificate[0], config.Certificates[0].Certificate[0]) {
		t.Fatal("cert not retained", err)
	}
	info, err := os.Stat(filepath.Join(dir, "panel-https.pem"))
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("insecure key file")
	}
	if _, err = (Options{Cert: "cert.pem"}).certificate(dir, ""); err == nil {
		t.Fatal("missing key accepted")
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer rctl_personal" || r.Header.Get("X-Realmctl-Operator") != "" {
			http.Error(w, "not a user", 403)
			return
		}
		w.WriteHeader(200)
	}))
	defer origin.Close()
	addr, _ := url.Parse(origin.URL)
	proxy := httputil.NewSingleHostReverseProxy(addr)
	direct := proxy.Director
	proxy.Director = func(r *http.Request) { direct(r); authorizeUpstream(r, "owner-secret") }
	ts := httptest.NewUnstartedServer(handler("one-time", proxy))
	ts.TLS = config
	ts.StartTLS()
	defer ts.Close()
	leaf, err := x509.ParseCertificate(again.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "panel.example.org"}}}
	defer client.CloseIdleConnections()
	for _, p := range []string{"/api/login", "/api/overview"} {
		req, _ := http.NewRequest("POST", ts.URL+p, strings.NewReader(`{"token":"rctl_personal"}`))
		if p != "/api/login" {
			req.Header.Set("Authorization", "Bearer rctl_personal")
		}
		req.Header.Set("X-Realmctl-Operator", "impersonation")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.TLS == nil || res.TLS.Version != tls.VersionTLS13 || res.StatusCode != 200 {
			t.Fatal(p, res.Status)
		}
	}
}
