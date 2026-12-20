package apitls

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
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
)

func TestLocalRenewal(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	first, err := Local(dir, "api.example.org", now)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM([]byte(first.Info.CA)) {
		t.Fatal("invalid CA")
	}
	check := func(b *Bundle, host string, at time.Time) {
		t.Helper()
		leaf := b.Pair.Leaf
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: host, CurrentTime: at}); err != nil {
			t.Fatal(err)
		}
		if b.Info.Fingerprint != fmt.Sprintf("%X", sha256.Sum256(leaf.Raw)) || b.Info.CA != first.Info.CA || b.Info.CAFingerprint != first.Info.CAFingerprint {
			t.Fatal("incorrect certificate identity")
		}
		raw, _ := json.Marshal(b.Info)
		if bytes.Contains(raw, []byte("PRIVATE")) || !strings.Contains(b.Info.Certificate, "BEGIN CERTIFICATE") {
			t.Fatal("unsafe export")
		}
	}
	check(first, "api.example.org", now)
	second, err := Local(dir, "api.example.org", now.Add(24*time.Hour))
	if err != nil || second.Info.Fingerprint != first.Info.Fingerprint {
		t.Fatal("restart rotated leaf", err)
	}
	next := *first.Info.RenewAt
	renewed, err := Local(dir, "api.example.org", next)
	if err != nil || renewed.Info.Fingerprint == first.Info.Fingerprint || !renewed.Info.Expires.After(first.Info.Expires) {
		t.Fatal("renewal", err)
	}
	check(renewed, "api.example.org", next)
	for _, name := range []string{"192.0.2.1", "2001:db8::5", "api.example.net"} {
		b, err := Local(dir, name, next)
		if err != nil {
			t.Fatal(err)
		}
		check(b, name, next)
		if b.Pair.Leaf.VerifyHostname("api.example.org") == nil {
			t.Fatal("stale name")
		}
	}
	for _, file := range []string{localFile, rootFile} {
		info, err := os.Stat(filepath.Join(dir, "api-tls", file))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("incorrect permissions", err)
		}
	}
	if err := os.Remove(filepath.Join(dir, "api-tls", rootFile)); err != nil {
		t.Fatal(err)
	}
	if _, err = Local(dir, "api.example.org", now); err == nil {
		t.Fatal("silently replaced lost CA")
	}
}
func TestPrivateCacheGuards(t *testing.T) {
	for _, name := range []string{"", localFile, rootFile, accountFile, publicFile} {
		t.Run("link-"+name, func(t *testing.T) {
			dir := t.TempDir()
			outside := t.TempDir()
			sub := filepath.Join(dir, "api-tls")
			if name != "" {
				if err := os.Mkdir(sub, 0700); err != nil {
					t.Fatal(err)
				}
				sub = filepath.Join(sub, name)
			}
			if err := os.Symlink(outside, sub); err != nil {
				t.Fatal(err)
			}
			var err error
			switch name {
			case accountFile:
				_, err = accountKey(filepath.Join(dir, "api-tls"))
			case publicFile:
				_, err = LetsEncrypt().Cached(dir, "api.example.org", time.Now())
			default:
				_, err = Local(dir, "api.example.org", time.Now())
			}
			if err == nil {
				t.Fatal("unsafe path accepted")
			}
			if files, _ := os.ReadDir(outside); len(files) > 0 {
				t.Fatal("wrote outside")
			}
		})
	}
	dir := t.TempDir()
	path, _ := directory(dir)
	if err := os.WriteFile(filepath.Join(path, rootFile), []byte("do not replace"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Local(dir, "api.example.org", time.Now()); err == nil {
		t.Fatal("replaced unreadable CA")
	}
	if err := os.Chmod(path, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := directory(dir); err == nil {
		t.Fatal("insecure directory accepted")
	}
}

func TestHTTPProofIsolation(t *testing.T) {
	const path = "/.well-known/acme-challenge/only"
	h := proofHandler("api.example.org", path, "proof")
	for _, tc := range []struct {
		method, host, uri string
		want              int
	}{
		{"GET", "api.example.org", path, 200}, {"GET", "API.example.org:80", path, 200}, {"HEAD", "api.example.org", path, 404},
		{"GET", "other.example.org", path, 404}, {"GET", "api.example.org", path + "?test", 404}, {"GET", "api.example.org", "/api/services", 404},
	} {
		req := httptest.NewRequest(tc.method, tc.uri, nil)
		req.Host = tc.host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want || (w.Body.String() == "proof") != (tc.want == 200) {
			t.Fatal(tc, w.Code)
		}
	}
}

// Optional integration test. The test CA, its management API and HTTP-01
// challenge server all run on loopback. No production directory is contacted.
func TestPebble(t *testing.T) {
	ca := os.Getenv("REALMCTL_TEST_PEBBLE_CA")
	if ca == "" {
		t.Skip("set REALMCTL_TEST_PEBBLE_CA for the local Pebble fixture")
	}
	raw, err := os.ReadFile(ca)
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(raw) {
		t.Fatal("fixture CA", err)
	}
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}, Timeout: 10 * time.Second}
	defer client.CloseIdleConnections()
	res, err := client.Get("https://localhost:15000/roots/0")
	if err != nil {
		t.Fatal(err)
	}
	pemRoot, err := io.ReadAll(res.Body)
	res.Body.Close()
	certRoots := x509.NewCertPool()
	if err != nil || !certRoots.AppendCertsFromPEM(pemRoot) {
		t.Fatal("issued CA", err)
	}
	issuer := &Issuer{directoryURL: "https://localhost:14000/dir", httpClient: client, challengePort: "5002", roots: certRoots}
	dir := t.TempDir()
	for _, name := range []string{"localhost", "127.0.0.1"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			addrs, err := net.LookupHost(name)
			if err != nil || len(addrs) == 0 || !net.ParseIP(addrs[0]).IsLoopback() {
				t.Fatal("test names must resolve to loopback only")
			}
			b, err := issuer.Obtain(ctx, dir, name, addrs[0])
			if err != nil {
				t.Fatal(err)
			}
			if b.Info.Mode != ACME || b.Info.CA != "" || b.Info.RenewAt == nil || b.Pair.Leaf.VerifyHostname(name) != nil {
				t.Fatal("incorrect response")
			}
			if net.ParseIP(name) != nil && b.Info.Expires.After(time.Now().Add(8*24*time.Hour)) {
				t.Fatal("IP must use shortlived")
			}
			if err = SavePublic(dir, b); err != nil {
				t.Fatal(err)
			}
			got, err := issuer.Cached(dir, name, time.Now())
			if err != nil || got.Info.Fingerprint != b.Info.Fingerprint {
				t.Fatal("missing issued cert", err)
			}
			if _, err = LetsEncrypt().Cached(dir, name, time.Now()); err == nil {
				t.Fatal("untrusted root accepted")
			}
			if got, err = issuer.Cached(dir, name, b.Info.Expires.Add(time.Hour)); err != nil || got != nil {
				t.Fatal("expired cache reuse")
			}
		})
	}
}
