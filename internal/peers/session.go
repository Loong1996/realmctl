package peers

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/sshlink"
)

const sessionGreeting = "realmctl-peer-v1\n"

// Bind the local command to the exact advertised listener and identity. A
// change of address invalidates the old selector, just as it would for TCP.
func sessionSelector(id, addr string) [32]byte {
	return sha256.Sum256([]byte(id + "\n" + addr))
}

func (m *Manager) serveSession(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" || !(r.Method == http.MethodPost && r.URL.Path == "/pair" || wireOperation(r.Method, r.URL.Path)) {
		http.NotFound(w, r)
		return
	}
	m.servePeer(w, r)
}

// The fallback is entirely inside DialTLSContext. An invitation, API body or
// confirmed update can never be sent over one route and replayed on another.
func (tr *peerTransport) dialSSH(ctx context.Context, dir string, peer model.LinkedServer) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	if peer.SSHSession && tr.sshMode() == "session" {
		conn, err := tr.openSession(ctx, dir, peer)
		if err != nil {
			tr.mode.Store("") // re-evaluate the route on the next request
		}
		return conn, err
	}
	raw, err := sshlink.Dial(ctx, dir, peer.SSH, peer.Address)
	if err == nil {
		conn := tls.Client(raw, tr.TLSClientConfig)
		err = conn.HandshakeContext(ctx)
		if err == nil {
			tr.mode.Store("forward")
			return conn, nil
		}
		err = sshlink.ForwardFailure(raw, err)
		_ = raw.Close()
	}
	if !peer.SSHSession || !errors.Is(err, sshlink.ErrForwardDenied) || ctx.Err() != nil {
		return nil, err
	}
	return tr.openSession(ctx, dir, peer)
}

func (tr *peerTransport) openSession(ctx context.Context, dir string, peer model.LinkedServer) (net.Conn, error) {
	raw, err := sshlink.DialSession(ctx, dir, peer.SSH, peer.Address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	selector := sessionSelector(fingerprint(peer.Certificate), peer.Address)
	var greeting [len(sessionGreeting)]byte
	if _, err = raw.Write(selector[:]); err == nil {
		_, err = io.ReadFull(raw, greeting[:])
	}
	if err != nil || string(greeting[:]) != sessionGreeting {
		_ = raw.Close()
		return nil, sshlink.ErrSession
	}
	conn := tls.Client(raw, tr.TLSClientConfig)
	if err = conn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	tr.mode.Store("session")
	return conn, nil
}
