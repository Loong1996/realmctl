package peers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/sshlink"
)

// Limit both ends to the panel's operational API. Never accept arbitrary
// URLs, nested controller paths, identity management or client-supplied headers.
func allowedOperation(method, path string) bool {
	if !strings.HasPrefix(path, "/api/") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(path, "/api/"), "/")
	if len(parts) == 4 && parts[0] == "usage" && method == http.MethodGet {
		for _, part := range parts[1:] {
			if part == "" || part == "." || part == ".." || strings.ContainsAny(part, `\%?#`) {
				return false
			}
		}
		return true
	}
	if len(parts) == 2 {
		if parts[1] == "" || parts[1] == "." || parts[1] == ".." || strings.ContainsAny(parts[1], "\\%?#") {
			return false
		}
		switch parts[0] {
		case "history", "metrics":
			return method == http.MethodGet
		case "rules", "allows", "targets":
			return method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
		}
	}
	if len(parts) != 1 {
		return false
	}
	switch method {
	case http.MethodGet:
		switch parts[0] {
		case "overview", "rules", "allows", "settings", "events", "preview", "history", "config", "snapshot", "metrics", "traffic":
			return true
		}
	case http.MethodPost:
		switch parts[0] {
		case "rules", "allows", "targets", "sync", "changes", "check":
			return true
		}
	case http.MethodPut:
		return parts[0] == "settings" || parts[0] == "traffic"
	}
	return false
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

type auditWriter struct {
	http.ResponseWriter
	status int
}

func (w *auditWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (m *Manager) servePeer(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) != 1 {
		fail(w, http.StatusForbidden, "需要已配对的客户端证书")
		return
	}
	id := fingerprint(r.TLS.PeerCertificates[0].Raw)
	if r.Method == http.MethodPost && r.URL.Path == "/reverse/accept" {
		m.acceptReverse(w, r, id)
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/reverse/claim" {
		m.claimReverse(w, r, id)
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/reverse/next" {
		m.nextReverse(w, r, id)
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/pair" {
		var input claim
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
			fail(w, http.StatusBadRequest, "配对请求无效")
			return
		}
		response, err := m.accept(id, input)
		if err != nil {
			fail(w, http.StatusForbidden, "配对失败")
			return
		}
		reply(w, http.StatusOK, response)
		return
	}
	m.serveOperation(w, r, id, false)
}

func (m *Manager) serveOperation(w http.ResponseWriter, r *http.Request, id string, reverse bool) {
	if !wireOperation(r.Method, r.URL.Path) || r.URL.RawQuery != "" {
		http.NotFound(w, r)
		return
	}
	// Check the current grant on every request, including reused connections.
	st := m.store.Snapshot()
	var actor model.Controller
	for _, c := range st.Controllers {
		if c.ID == id {
			actor = c
			break
		}
	}
	if actor.Reverse != reverse || (!reverse && st.Settings.PeerListen == "") || (actor.Role != Read && actor.Role != Manage) {
		fail(w, http.StatusForbidden, "此服务器未授权或已撤销授权，请重新配对")
		return
	}
	if actor.Role == Read && r.Method != http.MethodGet {
		fail(w, http.StatusForbidden, "只有只读权限，请联系被控端管理员")
		return
	}
	logged := &auditWriter{ResponseWriter: w, status: http.StatusOK}
	ctx := context.WithValue(r.Context(), callerKey{}, actor)
	if by := r.Header.Get("X-Realmctl-Operator"); validName(by) {
		ctx = WithOperator(ctx, by)
	}
	req := r.WithContext(ctx)
	m.operations.ServeHTTP(logged, req)
	if r.Method != http.MethodGet && logged.status >= 200 && logged.status < 300 {
		_ = m.store.Update(func(st *model.State) error {
			model.AddEvent(st, "info", fmt.Sprintf("管理端 %s（%s）提交了 %s %s", actor.Name, id[:12], r.Method, r.URL.Path))
			return nil
		})
	}
}

type transportKey struct {
	id, addr, ssh, via string
	session            bool
}

type peerTransport struct {
	*http.Transport
	mode atomic.Value
}

func (tr *peerTransport) sshMode() string {
	s, _ := tr.mode.Load().(string)
	return s
}

// A pool is scoped to one certificate, destination and SSH route. No
// request can reuse a connection from another authenticated server.
func (m *Manager) transport(identity *tls.Certificate, peer model.LinkedServer, via string) (*peerTransport, error) {
	key := transportKey{fingerprint(peer.Certificate), peer.Address, peer.SSH, via, peer.SSHSession}
	m.mu.Lock()
	defer m.mu.Unlock()
	if tr := m.transports[key]; tr != nil {
		return tr, nil
	}
	config, err := clientTLS(identity, peer.Certificate)
	if err != nil {
		return nil, err
	}
	tr := &peerTransport{Transport: &http.Transport{TLSClientConfig: config, TLSHandshakeTimeout: 8 * time.Second,
		IdleConnTimeout: 25 * time.Second, MaxIdleConnsPerHost: 3, MaxConnsPerHost: 6,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext}}
	if peer.SSH != "" {
		tr.DialTLSContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return tr.dialSSH(ctx, m.store.Dir(), peer)
		}
	}
	if len(m.transports) >= 256 {
		for k, v := range m.transports {
			v.CloseIdleConnections()
			delete(m.transports, k)
			break
		}
	}
	m.transports[key] = tr
	return tr, nil
}

func (m *Manager) call(ctx context.Context, peer model.LinkedServer, method, path string, body io.Reader, match string) (int, []byte, error) {
	if peer.Reverse {
		return m.reverseCall(ctx, peer.ID, method, path, body, match)
	}
	m.mu.Lock()
	identity, err := m.identityLocked()
	m.mu.Unlock()
	if err != nil {
		return 0, nil, err
	}
	if peer.ID == fingerprint(identity.Certificate[0]) {
		return 0, nil, errors.New("不能连接自身。不同服务器需要独立的数据目录和身份。")
	}
	var via string
	if peer.SSH != "" {
		if ctx, via, err = sshlink.PinRoute(ctx, m.store.Dir(), peer.SSH); err != nil {
			return 0, nil, err
		}
	}
	transport, err := m.transport(identity, peer, via)
	if err != nil {
		return 0, nil, err
	}
	// RoundTrip does not follow redirects. No local bearer token, cookies,
	// proxy environment variables or forwarded headers cross this boundary.
	u := url.URL{Scheme: "https", Host: peer.Address, Path: path}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return 0, nil, errors.New("服务器地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	if by := Operator(ctx); by != "" {
		req.Header.Set("X-Realmctl-Operator", by)
	}
	if match != "" {
		req.Header.Set("If-Match", match)
	}
	res, err := transport.RoundTrip(req)
	if err != nil {
		var certErr *tls.CertificateVerificationError
		if errors.As(err, &certErr) {
			return 0, nil, errors.New("服务器证书与配对记录不符或已过期，请核对后重新配对")
		}
		if peer.SSH != "" {
			if errors.Is(err, sshlink.ErrForwardDenied) && !peer.SSHSession {
				return 0, nil, errors.New("目标机未允许 SSH 端口转发。请在「批量升级」将目标机更新至 v0.6.1 或更高版本，再通过「接管」或「安装并配对」启用专用会话")
			}
			return 0, nil, sshlink.PeerError(err)
		}
		return 0, nil, errors.New("无法连接被控端，请检查管理地址、网络和监听状态")
	}
	defer res.Body.Close()
	const limit = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit || !json.Valid(raw) || res.StatusCode >= 300 && res.StatusCode < 400 {
		return 0, nil, errors.New("被控端返回的数据无效或超过 8 MiB")
	}
	return res.StatusCode, raw, nil
}

func (m *Manager) Read(ctx context.Context, peer model.LinkedServer, path string) (int, []byte, error) {
	if !allowedOperation(http.MethodGet, path) {
		return 0, nil, errors.New("不支持该操作")
	}
	return m.call(ctx, peer, http.MethodGet, path, nil, "")
}

func (m *Manager) Forward(w http.ResponseWriter, r *http.Request) {
	path := "/api/" + r.PathValue("operation")
	if !allowedOperation(r.Method, path) || r.URL.RawQuery != "" {
		fail(w, http.StatusNotFound, "此操作仅供本机管理")
		return
	}
	var peer model.LinkedServer
	for _, s := range m.store.Snapshot().Servers {
		if s.ID == r.PathValue("id") {
			peer = s
			break
		}
	}
	if peer.ID == "" {
		fail(w, http.StatusNotFound, "本机没有该服务器，请重新选择")
		return
	}
	timeout := 52 * time.Second
	if r.Method == http.MethodGet {
		timeout = 12 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	status, body, err := m.call(ctx, peer, r.Method, path, http.MaxBytesReader(w, r.Body, 1<<20), r.Header.Get("If-Match"))
	if err != nil {
		msg := err.Error()
		if r.Method != http.MethodGet {
			msg += "。操作结果未知，请刷新核对。"
		}
		fail(w, http.StatusBadGateway, msg)
		return
	}
	if status == http.StatusUnauthorized {
		status = http.StatusForbidden
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// ResetSSHPools stops reuse after a local change of route without interrupting
// an in-flight call. New calls re-evaluate the inventory and route first.
func (m *Manager) ResetSSHPools() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, tr := range m.transports {
		if key.ssh != "" {
			tr.CloseIdleConnections()
			delete(m.transports, key)
		}
	}
}
