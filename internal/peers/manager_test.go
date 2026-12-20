package peers

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/store"
)

func testManager(t *testing.T, online bool) *Manager {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := New(st, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reply(w, 200, struct{}{}) }))
	t.Cleanup(m.Close)
	if online {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := ln.Addr().String()
		ln.Close()
		if err := m.Listen(address); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

func TestInvitesExpireAreSingleUseAndCannotChangePermissions(t *testing.T) {
	managed := testManager(t, true)
	a, b := testManager(t, false), testManager(t, false)
	inv, err := managed.Invite("", Read)
	if err != nil {
		t.Fatal(err)
	}
	managed.mu.Lock()
	for k, v := range managed.invites {
		v.expires = time.Now().Add(-time.Second)
		managed.invites[k] = v
	}
	managed.mu.Unlock()
	if _, err := a.Connect(context.Background(), inv.Code, ""); err == nil {
		t.Fatal("accepted expired code")
	}
	inv, err = managed.Invite("", Read)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = managed.Connect(context.Background(), inv.Code, ""); err == nil {
		t.Fatal("self-pairing")
	}
	var wg sync.WaitGroup
	paired := make(chan bool, 2)
	for _, m := range []*Manager{a, b} {
		wg.Add(1)
		go func(m *Manager) {
			defer wg.Done()
			_, err := m.Connect(context.Background(), inv.Code, "B")
			paired <- err == nil
		}(m)
	}
	wg.Wait()
	if (<-paired) == (<-paired) {
		t.Fatal("expected one successful redemption")
	}
	dir := managed.Directory()
	if len(dir.Controllers) != 1 || dir.Controllers[0].Role != Read || dir.Invitations != 0 {
		t.Fatal(dir)
	}
	stored, err := os.ReadFile(filepath.Join(managed.store.Dir(), "state.json"))
	if err != nil || strings.Contains(string(stored), "PRIVATE KEY") || strings.Contains(string(stored), inv.Code) {
		t.Fatal("incorrect persistence")
	}
}

func TestHandshakePinnedToInvitedIdentity(t *testing.T) {
	server, other := testManager(t, true), testManager(t, true)
	client := testManager(t, false)
	invite, err := server.Invite("", Manage)
	if err != nil {
		t.Fatal(err)
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(invite.Code, invitePrefix))
	if err != nil {
		t.Fatal(err)
	}
	var msg pairingOffer
	if err := json.Unmarshal(data, &msg); err != nil {
		t.Fatal(err)
	}
	msg.Address = other.Directory().Listen
	data, _ = json.Marshal(msg)
	if _, err := client.Connect(context.Background(), invitePrefix+base64.RawURLEncoding.EncodeToString(data), ""); err == nil || !strings.Contains(err.Error(), "证书") {
		t.Fatalf("unexpected certificate verification result: %v", err)
	}
	if len(other.Directory().Controllers) != 0 || server.Directory().Invitations != 1 {
		t.Fatal("wrong receiver accepted invitation")
	}
	cert, err := clientTLS(&tls.Certificate{}, msg.Certificate)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := tls.Dial("tcp", server.Directory().Listen, cert)
	if err == nil { // TLS 1.3 may deliver the server's alert after the local handshake.
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.Write([]byte("GET /api/overview HTTP/1.1\r\nHost: realmctl.internal\r\n\r\n"))
		if n, _ := conn.Read(make([]byte, 1)); n > 0 {
			t.Fatal("received HTTP response without a client certificate")
		}
	}
}

func TestPeerListenerConflictPreservesWorkingListener(t *testing.T) {
	m := testManager(t, true)
	address := m.Directory().Listen
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := m.Listen(ln.Addr().String()); err == nil {
		t.Fatal("opened a port already in use")
	}
	if got := m.Directory(); !got.Running || got.Listen != address {
		t.Fatal(got)
	}
	if err := m.store.Update(func(s *model.State) error {
		s.Rules = append(s.Rules, model.Rule{ListenPort: 15555, Enabled: false})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.Listen("127.0.0.1:15555"); err == nil {
		t.Fatal("reserved disabled mapping port")
	}
	if _, err := m.Invite("", Manage); err != nil {
		t.Fatal(err)
	}
	if err := m.Listen(""); err != nil {
		t.Fatal(err)
	}
	if got := m.Directory(); got.Running || got.Listen != "" || got.Invitations != 0 {
		t.Fatal(got)
	}
}

func TestSSHEnrollmentDoesNotMoveExistingListener(t *testing.T) {
	// Refuse even a running non-default loopback listener; a stale review
	// must not close anyone's live management channel.
	m := testManager(t, true)
	before := m.Directory()
	if err := m.EnsureSSHListener(); err == nil {
		t.Fatal("changed management port")
	}
	after := m.Directory()
	if !after.Running || before.Listen != after.Listen {
		t.Fatal("lost existing listener")
	}
	inv, err := m.Invite("", Read)
	if err != nil || InvitationServer(inv.Code) != fingerprint(m.identity.Certificate[0]) || InvitationServer("invalid") != "" {
		t.Fatal("invalid public identity", err)
	}
}
