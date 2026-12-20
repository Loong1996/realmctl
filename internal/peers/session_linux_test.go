package peers

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSessionPeerOnly(t *testing.T) {
	b, a := testManager(t, true), testManager(t, false)
	inv, err := b.Invite("", Read)
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(inv.Code, invitePrefix))
	var offer pairingOffer
	if err != nil || json.Unmarshal(data, &offer) != nil || !offer.SSHSession {
		t.Fatal("loopback offer lacks SSH support", err)
	}
	id := fingerprint(offer.Certificate)
	selector := sessionSelector(id, offer.Address)
	socket := sessionAddress(os.Getpid(), selector)
	for _, wrong := range [][32]byte{sessionSelector("other", offer.Address), sessionSelector(id, "127.0.0.1:22")} {
		if c, err := net.DialUnix("unix", nil, sessionAddress(os.Getpid(), wrong)); err == nil {
			c.Close()
			t.Fatal("unexpected service endpoint")
		}
	}
	cert, err := a.identityLocked()
	if err != nil {
		t.Fatal(err)
	}
	config, err := clientTLS(cert, offer.Certificate)
	if err != nil {
		t.Fatal(err)
	}
	open := func(context.Context, string, string) (net.Conn, error) {
		c, err := net.DialUnix("unix", nil, socket)
		if err == nil && (!sameOwner(c, os.Getpid()) || sameOwner(c, os.Getpid()+1)) {
			t.Error("wrong process identity check")
		}
		return c, err
	}
	// Kernel credentials alone must never authenticate a controller.
	anonymous := config.Clone()
	anonymous.Certificates = nil
	plain, err := open(t.Context(), "", "")
	if err != nil {
		t.Fatal(err)
	}
	conn := tls.Client(plain, anonymous)
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if err := conn.Handshake(); err == nil {
		if _, err := conn.Write([]byte("GET /api/rules HTTP/1.1\r\nHost: local\r\n\r\n")); err == nil {
			if n, _ := conn.Read(make([]byte, 64)); n != 0 {
				t.Error("accepted uncredentialed connection")
			}
		}
	}
	conn.Close()
	tr := &http.Transport{TLSClientConfig: config, DialContext: open, MaxConnsPerHost: 1}
	defer tr.CloseIdleConnections()
	payload, _ := json.Marshal(claim{Name: "controller", Secret: offer.Secret})
	check := func(method, path string, expected int) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, "https://"+offer.Address+path, bytes.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		res, err := tr.RoundTrip(req)
		if err != nil {
			t.Fatal(path, err)
		}
		io.Copy(io.Discard, res.Body)
		res.Body.Close()
		if res.StatusCode != expected {
			t.Fatal(method, path, res.StatusCode, "want", expected)
		}
	}
	check("GET", "/api/overview", 403)
	for _, op := range []string{"/api/peers", "/api/ssh/updates", "/reverse/claim", "/reverse/next", "/reverse/accept", "/pair?x=1", "/api/rules?x=1"} {
		check("POST", op, 404)
	}
	check("POST", "/pair", 200)
	check("POST", "/pair", 403)
	check("GET", "/api/overview", 200)
	check("POST", "/api/rules", 403)
	actor := fingerprint(cert.Certificate[0])
	if err := b.Controller(actor, Manage); err != nil {
		t.Fatal(err)
	}
	check("POST", "/api/rules", 200)
	if err := b.Controller(actor, ""); err != nil {
		t.Fatal(err)
	}
	check("GET", "/api/overview", 403)
	if err := b.Listen(""); err != nil {
		t.Fatal(err)
	}
	if c, err := open(t.Context(), "", ""); err == nil {
		c.Close()
		t.Fatal("session still accepts after disabling management")
	}
}

func TestSessionRejectsInvalidService(t *testing.T) {
	for _, pid := range []string{"", "1", "0001", "-1", "1/../self", "self", "1212121212121"} {
		if err := RunSession(pid); err == nil {
			t.Fatal("invalid PID", pid)
		}
	}
}
