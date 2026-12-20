package daemon

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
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
	"realmctl/internal/apitls"
	"realmctl/internal/console"
	"realmctl/internal/engine"
	"realmctl/internal/store"
)

func certFixture(t *testing.T, issuer publicIssuer) (*listenerController, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := api.New(engine.New(dir, dir, st, nil, nil))
	c, err := startListener(st, s, APIOptions{}, issuer)
	if err != nil {
		t.Fatal(err)
	}
	s.APIController = c
	t.Cleanup(func() { c.Shutdown(context.Background()); s.Peers.Close() })
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return c, addr
}

func TestAutomaticTLSAndLiveRenewal(t *testing.T) {
	c, addr := certFixture(t, apitls.LetsEncrypt())
	opts := APIOptions{Listen: addr, Origin: "https://api.example.org:8555", TLSMode: apitls.Auto}
	status, err := c.Apply(opts, c.Status().Revision)
	if err != nil || !status.Active || status.TLS == nil || !status.ManagedTLS {
		t.Fatal("not active", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(status.TLS.CA)) {
		t.Fatal("no root")
	}
	dial := func() *tls.Conn {
		t.Helper()
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", addr, &tls.Config{RootCAs: roots, ServerName: "api.example.org"})
		if err != nil {
			t.Fatal(err)
		}
		return conn
	}
	conn := dial()
	defer conn.Close()
	reader := bufio.NewReader(conn)
	request := func(path string, want int) {
		t.Helper()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: api.example.org\r\n\r\n", path); err != nil {
			t.Fatal(err)
		}
		r, err := http.ReadResponse(reader, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != want || bytes.Contains(body, []byte("BEGIN")) {
			t.Fatal("public path", path, r.StatusCode)
		}
	}
	request("/api/services/api", 404)
	request("/api/v1/servers", 401)
	mux := c.service.Handler()
	for _, auth := range []bool{false, true} {
		r := httptest.NewRequest("GET", "/api/services/api", nil)
		if auth {
			r.Header.Set("Authorization", "Bearer "+c.state.Snapshot().Settings.Token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if !auth && w.Code != 401 {
			t.Fatal("unauthorized", w.Code)
		}
		if auth && (w.Code != 200 || !strings.Contains(w.Body.String(), "ca_pem") || strings.Contains(w.Body.String(), "PRIVATE")) {
			t.Fatal("owner certificate view", w.Code)
		}
	}
	if _, err = apitls.Local(c.state.Dir(), "changed.example.org", time.Now()); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.renew()
	c.mu.Unlock()
	renewed := c.Status()
	if renewed.TLS.Fingerprint == status.TLS.Fingerprint || renewed.TLS.CAFingerprint != status.TLS.CAFingerprint {
		t.Fatal("wanted new leaf with original trust")
	}
	request("/api/v1/servers", 401) // same established connection
	after := dial()
	defer after.Close()
	if after.ConnectionState().PeerCertificates[0].Equal(conn.ConnectionState().PeerCertificates[0]) {
		t.Fatal("still served old certificate")
	}
	c.Shutdown(context.Background())
	reopened, err := StartListener(c.state, c.service, APIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Shutdown(context.Background())
	current := reopened.Status()
	if current.TLS == nil || current.TLS.Fingerprint != renewed.TLS.Fingerprint {
		t.Fatal("restart lost certificate")
	}
	if _, err = reopened.Apply(APIOptions{Disabled: true}, current.Revision); err != nil {
		t.Fatal(err)
	}
	if reopened.Status().TLS != nil || reopened.Status().Active {
		t.Fatal("inactive listener kept TLS state")
	}
}

type issueOutcome struct {
	value *apitls.Bundle
	err   error
}
type fakeIssuer struct{ requests chan chan issueOutcome }

func (*fakeIssuer) Cached(string, string, time.Time) (*apitls.Bundle, error) { return nil, nil }
func (i *fakeIssuer) Obtain(ctx context.Context, dir, host, ip string) (*apitls.Bundle, error) {
	results := make(chan issueOutcome, 1)
	select {
	case i.requests <- results:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case done := <-results:
		return done.value, done.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (i *fakeIssuer) next(t *testing.T) chan issueOutcome {
	t.Helper()
	select {
	case ch := <-i.requests:
		return ch
	case <-time.After(3 * time.Second):
		t.Fatal("order did not start")
	}
	return nil
}
func awaitOrder(t *testing.T, c *listenerController) console.ListenerStatus {
	t.Helper()
	for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
		if v := c.Status(); v.Pending == nil && !v.Renewing {
			return v
		}
		time.Sleep(time.Millisecond * 5)
	}
	t.Fatal("order did not finish")
	return console.ListenerStatus{}
}

func TestPendingOrderLifecycle(t *testing.T) {
	fake := &fakeIssuer{requests: make(chan chan issueOutcome, 1)}
	c, addr := certFixture(t, fake)
	old := APIOptions{Listen: addr, Origin: "https://old.example.org"}
	if _, err := c.Apply(old, c.Status().Revision); err != nil {
		t.Fatal(err)
	}
	cfg := APIOptions{Listen: addr, Origin: "https://api.example.org", TLSMode: apitls.ACME, AcceptTerms: true}
	start := func() console.ListenerStatus {
		t.Helper()
		v, err := c.Apply(cfg, c.Status().Revision)
		if err != nil || v.Pending == nil || *v.Pending != cfg || !v.Active || v.Config != old {
			t.Fatal("not pending", err)
		}
		current, err := console.ReadListener(c.state.Dir())
		if err != nil || current != old {
			t.Fatal("overwrote live config")
		}
		return v
	}
	checkOld := func() {
		res, err := (&http.Client{Timeout: 2 * time.Second}).Get("http://" + addr + "/.well-known/oauth-authorization-server")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if !bytes.Contains(b, []byte(old.Origin)) {
			t.Fatal("changed issuer too soon")
		}
	}
	before := c.Status()
	v := start()
	req := fake.next(t)
	checkOld()
	if _, err := c.Apply(old, before.Revision); !errors.Is(err, console.ErrChanged) {
		t.Fatal(err)
	}
	if _, err := c.Cancel(before.Revision); !errors.Is(err, console.ErrChanged) {
		t.Fatal("accepted stale cancellation")
	}
	if _, err := c.Cancel(v.Revision); err != nil {
		t.Fatal(err)
	}
	req <- issueOutcome{err: errors.New("too late")}
	start()
	fake.next(t) <- issueOutcome{err: errors.New("verification failed")}
	if result := awaitOrder(t, c); result.TLSProblem == "" || result.Config != old || !result.Active {
		t.Fatal("lost prior listener")
	}
	checkOld()

	v = start()
	leaf, err := apitls.Local(t.TempDir(), "api.example.org", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	leaf.Info.Mode = apitls.ACME
	fake.next(t) <- issueOutcome{value: leaf}
	result := awaitOrder(t, c)
	if !result.Active || result.Config != cfg || result.TLS == nil || result.TLSProblem != "" || result.Revision == v.Revision {
		t.Fatal("did not commit order")
	}
	if got, err := console.ReadListener(c.state.Dir()); err != nil || got != cfg {
		t.Fatal("config not saved")
	}
	if _, err = os.Stat(filepath.Join(c.state.Dir(), "api-tls", "public.pem")); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.renew()
	c.mu.Unlock()
	fake.next(t) <- issueOutcome{err: errors.New("renewal failed")}
	result = awaitOrder(t, c)
	if result.RetryAt == nil || !result.Active || result.TLSProblem == "" || result.TLS.Fingerprint != leaf.Info.Fingerprint {
		t.Fatal("renewal fallback")
	}
	if _, err = c.Apply(APIOptions{Disabled: true}, result.Revision); err != nil {
		t.Fatal(err)
	}
	if c.Status().RetryAt != nil || c.Status().Active {
		t.Fatal("retry after disable")
	}
}

func TestCertificateOptionsValidation(t *testing.T) {
	c, addr := certFixture(t, apitls.LetsEncrypt())
	for _, v := range []APIOptions{
		{Listen: addr, Origin: "https://example.org", TLSMode: "none"},
		{Listen: addr, Origin: "https://example.org", TLSMode: apitls.Auto, Cert: "/etc/cert.pem"},
		{Listen: addr, Origin: "https://example.org", TLSMode: apitls.ACME},
		{Listen: addr, Origin: "https://127.0.0.1", TLSMode: apitls.ACME, AcceptTerms: true},
		{Listen: addr, Origin: "https://192.168.1.3", TLSMode: apitls.ACME, AcceptTerms: true},
		{Listen: addr, Origin: "https://0.0.0.0", TLSMode: apitls.Auto},
		{Listen: addr, Origin: "http://example.org", TLSMode: apitls.Auto},
		{Listen: addr, Origin: "https://api.example.org", AcceptTerms: true},
	} {
		b, _ := json.Marshal(map[string]any{"config": v, "revision": c.Status().Revision, "confirm": true})
		req := httptest.NewRequest("PUT", "/api/services/api", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.state.Snapshot().Settings.Token)
		w := httptest.NewRecorder()
		c.service.Handler().ServeHTTP(w, req)
		if w.Code != 400 || c.Status().Active || c.Status().Pending != nil {
			t.Fatal("accepted invalid options", v, w.Code)
		}
	}
}
