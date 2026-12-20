package daemon

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/api"
	"realmctl/internal/console"
	"realmctl/internal/engine"
	"realmctl/internal/store"
)

func TestLiveListenerSwapAndRollback(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := api.New(engine.New(dir, dir, st, nil, nil))
	c, err := StartListener(st, s, APIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s.APIController = c
	defer c.Shutdown(context.Background())
	mux := s.Handler()
	put := func(rev string, opts console.Listener, want int) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"config": opts, "revision": rev, "confirm": true})
		req := httptest.NewRequest("PUT", "/api/services/api", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+st.Snapshot().Settings.Token)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatal("change API", w.Code, w.Body.String())
		}
	}
	available := func() string {
		ln, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer ln.Close()
		return ln.Addr().String()
	}
	endpoint := available()
	first := console.Listener{Listen: endpoint, Origin: "https://api.example.org"}
	old := c.Status().Revision
	put(old, first, 200)
	if !c.Status().Active {
		t.Fatal("not active")
	}
	call := func(client *http.Client, base, path string, status int) string {
		t.Helper()
		r, err := client.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		if r.StatusCode != status {
			t.Fatal(r.StatusCode)
		}
		return string(body)
	}
	public := "http://" + first.Listen
	client := &http.Client{Timeout: 3 * time.Second}
	const meta = "/.well-known/oauth-authorization-server"
	for _, path := range []string{"/api/users", "/api/services", "/api/ssh", "/api/panel/security", "/"} {
		call(client, public, path, 404)
	}
	call(client, public, "/api/v1/servers", 401)
	if !strings.Contains(call(client, public, meta, 200), first.Origin) {
		t.Fatal("origin missing")
	}
	put(old, console.Listener{Disabled: true}, 412)
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	rev := c.Status().Revision
	for _, bad := range []console.Listener{
		{Listen: busy.Addr().String(), Origin: "https://busy.example.org"},
		{Listen: "0.0.0.0:9341", Origin: "https://api.example.org"},
		{Listen: available(), Origin: "http://api.example.org"},
		{Listen: available(), Origin: "https://api.example.org", Cert: "/missing.pem", Key: "/missing.key"},
		{Listen: available(), Origin: "https://api.example.org/path"},
		{Listen: "127.0.0.1:8686", Origin: first.Origin},
	} {
		put(rev, bad, 400)
		if got, e := console.ReadListener(dir); e != nil || got != first || c.Status().Config != first {
			t.Fatal("broken change modified existing listener", e)
		}
		call(client, public, "/api/v1/servers", 401)
	}
	// Replace loopback HTTP by TLS on the same port with no core restart.
	cert := httptest.NewTLSServer(http.NotFoundHandler())
	defer cert.Close()
	cp := cert.TLS.Certificates[0]
	key, err := x509.MarshalPKCS8PrivateKey(cp.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	next := console.Listener{Listen: endpoint, Origin: "https://new.example.org", Cert: filepath.Join(dir, "fullchain.pem"), Key: filepath.Join(dir, "privkey.pem")}
	if err = os.WriteFile(next.Cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cp.Certificate[0]}), 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(next.Key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	put(rev, next, 200)
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	client = &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	if !strings.Contains(call(client, "https://"+endpoint, meta, 200), next.Origin) {
		t.Fatal("new origin not applied")
	}
	put(c.Status().Revision, console.Listener{Disabled: true}, 200)
	if st.Snapshot().IntegrationPort != 0 || c.Status().Active {
		t.Fatal("port held after disable")
	}
	if _, err := client.Get("https://" + endpoint + meta); err == nil {
		t.Fatal("disabled listener reachable")
	}
	if !c.Status().Config.Disabled || c.Status().Config.Key != next.Key {
		t.Fatal("removed reusable settings")
	}
	if _, e := os.Lstat(filepath.Join(dir, "api-listener.json")); !os.IsNotExist(e) {
		t.Fatal("a rollback would find a stale listener")
	}
	if paused, e := console.ReadListener(dir); e != nil || paused != c.Status().Config {
		t.Fatal("paused configuration lost on restart", e)
	}
	put(c.Status().Revision, next, 200)
	call(client, "https://"+endpoint, "/api/v1/servers", 401)
	c.Shutdown(context.Background())
	reopened, err := StartListener(st, s, APIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Shutdown(context.Background())
	if !reopened.Status().Active || reopened.Status().Config != next {
		t.Fatal("not persisted")
	}
	call(client, "https://"+endpoint, meta, 200)
}

func TestCLIListenerWinsOverPanel(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := api.New(engine.New(dir, dir, st, nil, nil))
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	c, err := StartListener(st, s, APIOptions{Listen: addr, Origin: "https://example.org"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Shutdown(context.Background())
	if _, err = c.Apply(console.Listener{Disabled: true}, c.Status().Revision); err == nil || !c.Status().Active {
		t.Fatal("unexpected command-line override")
	}
}
