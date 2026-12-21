package peers

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"realmctl/internal/model"
	"realmctl/internal/ops"
)

const (
	Read   = "read"
	Manage = "manage"
)

type Store interface {
	Dir() string
	Snapshot() model.State
	Update(func(*model.State) error) error
}

type Manager struct {
	store      Store
	operations http.Handler
	mu         sync.Mutex
	srv        *http.Server
	session    *http.Server
	identity   *tls.Certificate
	lastErr    string
	invites    map[string]invitation
	transports map[transportKey]*peerTransport
	callbacks  map[string]context.CancelFunc
	queues     map[string]chan dispatch
	pending    map[string]dispatch
	closed     bool
}

func New(store Store, operations http.Handler) *Manager {
	return &Manager{store: store, operations: operations, invites: make(map[string]invitation), transports: make(map[transportKey]*peerTransport), callbacks: map[string]context.CancelFunc{}, queues: map[string]chan dispatch{}, pending: map[string]dispatch{}}
}

type callerKey struct{}

func Caller(ctx context.Context) (model.Controller, bool) {
	c, ok := ctx.Value(callerKey{}).(model.Controller)
	return c, ok
}

// Start restores only an explicitly configured listener. A bind failure must
// not stop existing forwarding or the local API that can fix the setting.
func (m *Manager) Start() error {
	m.mu.Lock()
	m.closed = false
	m.restoreCallbacksLocked()
	m.mu.Unlock()
	addr := m.store.Snapshot().Settings.PeerListen
	if addr == "" {
		return nil
	}
	err := m.Listen(addr)
	if err != nil {
		m.mu.Lock()
		m.lastErr = err.Error()
		m.mu.Unlock()
	}
	return err
}

func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closeLocked()
	m.closed = true
	for id, cancel := range m.callbacks {
		cancel()
		delete(m.callbacks, id)
	}
	for _, tr := range m.transports {
		tr.CloseIdleConnections()
	}
	clear(m.transports)
}

func (m *Manager) closeLocked() {
	m.invites = make(map[string]invitation)
	if m.session != nil {
		_ = m.session.Close()
		m.session = nil
	}
	if m.srv != nil {
		_ = m.srv.Close()
		m.srv = nil
	}
}

func (m *Manager) Listen(raw string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listenLocked(raw)
}

// EnsureSSHListener never replaces an existing interface or moves a peer
// listener in order to complete a new controller's enrollment.
func (m *Manager) EnsureSSHListener() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if current := m.store.Snapshot().Settings.PeerListen; current != "" {
		return errors.New("管理监听已改变，请重新检查")
	}
	return m.listenLocked("127.0.0.1:8688")
}

func (m *Manager) listenLocked(raw string) error {
	snapshot := m.store.Snapshot()
	addr, err := ops.PeerListen(snapshot, raw)
	if err != nil {
		return err
	}
	if m.srv != nil && m.srv.Addr == addr {
		return nil
	}
	var ln net.Listener
	var identity *tls.Certificate
	if addr != "" {
		identity, err = m.identityLocked()
		if err != nil {
			return err
		}
		ln, err = net.Listen("tcp", addr)
		if err != nil {
			return fmt.Errorf("无法监听 %s，请检查地址和端口占用：%w", addr, err)
		}
	}
	if snapshot.Settings.PeerListen != addr {
		err = m.store.Update(func(st *model.State) error {
			if _, err := ops.PeerListen(*st, addr); err != nil {
				return err
			}
			st.Settings.PeerListen = addr
			msg := "已关闭服务器远程管理"
			if addr != "" {
				msg = "已开启服务器远程管理，监听 " + addr
			}
			model.AddEvent(st, "info", msg)
			return nil
		})
		if err != nil {
			if ln != nil {
				_ = ln.Close()
			}
			return err
		}
	}
	m.closeLocked()
	m.lastErr = ""
	if ln == nil {
		return nil
	}
	m.srv = m.serveLocked(ln, addr, identity, false)
	// No secondary network port. A missing local socket must never prevent
	// a normal TCP listener from starting.
	host, _, _ := net.SplitHostPort(addr)
	if host == "127.0.0.1" || host == "::1" {
		selector := sessionSelector(fingerprint(identity.Certificate[0]), addr)
		if local := listenSession(selector); local != nil {
			m.session = m.serveLocked(local, addr, identity, true)
		}
	}
	return nil
}

func (m *Manager) serveLocked(ln net.Listener, addr string, identity *tls.Certificate, session bool) *http.Server {
	handler := m.servePeer
	if session {
		handler = m.serveSession
	}
	srv := &http.Server{
		Addr: addr, Handler: http.HandlerFunc(handler),
		ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 20 * time.Second,
		WriteTimeout: 60 * time.Second, IdleTimeout: 30 * time.Second,
		MaxHeaderBytes: 32 << 10,
	}
	go func() {
		err := srv.Serve(tls.NewListener(ln, serverTLS(identity)))
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.mu.Lock()
			if m.srv == srv {
				m.closeLocked()
				m.lastErr = err.Error()
			} else if m.session == srv {
				m.session = nil
			}
			m.mu.Unlock()
		}
	}()
	return srv
}

type ServerView struct {
	SSHMode string `json:"ssh_mode,omitempty"`
	SSH     string `json:"ssh,omitempty"`
	Reverse bool   `json:"reverse,omitempty"`
	Group   string `json:"group,omitempty"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Role    string `json:"role"`
	Created string `json:"created"`
}

func (m *Manager) viewLocked(s model.LinkedServer) ServerView {
	v := ServerView{ID: s.ID, SSH: s.SSH, Reverse: s.Reverse, Group: s.Group, Name: s.Name, Address: s.Address, Role: s.Role, Created: s.Created}
	if s.SSH != "" {
		for key, tr := range m.transports {
			if key.id == s.ID && key.ssh == s.SSH && key.addr == s.Address && key.session == s.SSHSession {
				v.SSHMode = tr.sshMode()
				break
			}
		}
	}
	return v
}

type Directory struct {
	LocalName   string             `json:"local_name"`
	Hostname    string             `json:"hostname"`
	Listen      string             `json:"listen"`
	Running     bool               `json:"running"`
	Error       string             `json:"error,omitempty"`
	Addresses   []string           `json:"addresses"`
	Servers     []ServerView       `json:"servers"`
	Controllers []model.Controller `json:"controllers"`
	Invitations int                `json:"invitations"`
}

func (m *Manager) Directory() Directory {
	host, _ := os.Hostname()
	ips := []string{}
	addrs, _ := net.InterfaceAddrs()
	for _, address := range addrs {
		if ip, ok := address.(*net.IPNet); ok && ip.IP.IsGlobalUnicast() {
			ips = append(ips, ip.IP.String())
		}
	}
	sort.Strings(ips)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireLocked()
	st := m.store.Snapshot()
	servers := make([]ServerView, 0, len(st.Servers))
	for _, s := range st.Servers {
		servers = append(servers, m.viewLocked(s))
	}
	return Directory{
		LocalName: st.LocalName, Hostname: host, Listen: st.Settings.PeerListen, Running: m.srv != nil,
		Error: m.lastErr, Addresses: ips, Servers: servers,
		Controllers: append([]model.Controller{}, st.Controllers...), Invitations: len(m.invites),
	}
}

// LocalLabel is a display name only. Connection addresses, TLS names and
// peer IDs never depend on it. New pairings may supply their own alias.
func LocalLabel(alias string) string {
	if alias == "" {
		alias, _ = os.Hostname()
	}
	if !validName(alias) {
		return "realmctl"
	}
	return alias
}

func (m *Manager) SetLocalName(name string, previous *string) error {
	if strings.IndexFunc(name, unicode.IsControl) != -1 {
		return errors.New("本机名称不能包含控制字符")
	}
	name = strings.TrimSpace(name)
	if name != "" && !validName(name) {
		return errors.New("本机名称最多 64 个字符")
	}
	return m.store.Update(func(st *model.State) error {
		if previous != nil && *previous != st.LocalName {
			return ops.ErrConflict
		}
		if name != st.LocalName {
			st.LocalName = name
			model.AddEvent(st, "info", "本机显示名称已更新为 "+LocalLabel(name))
		}
		return nil
	})
}

func validName(name string) bool {
	return name != "" && len([]rune(name)) <= 64 && strings.IndexFunc(name, unicode.IsControl) == -1
}

func (m *Manager) Controller(id, role string) error {
	if role != "" && role != Read && role != Manage {
		return errors.New("权限应为只读或管理")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	err := m.store.Update(func(st *model.State) error {
		for i, c := range st.Controllers {
			if c.ID != id {
				continue
			}
			if role == "" {
				st.Controllers = append(st.Controllers[:i], st.Controllers[i+1:]...)
				removeCallback(st, id)
				model.AddEvent(st, "info", "已撤销 "+c.Name+" 对本机的管理权限")
			} else {
				st.Controllers[i].Role = role
				model.AddEvent(st, "info", "已更新 "+c.Name+" 对本机的管理权限")
			}
			return nil
		}
		return errors.New("找不到该授权")
	})
	if err == nil && role == "" {
		m.stopCallbackLocked(id)
	}
	return err
}

func (m *Manager) Forget(id string) error {
	return m.store.Update(func(st *model.State) error {
		for i, s := range st.Servers {
			if s.ID == id {
				st.Servers = append(st.Servers[:i], st.Servers[i+1:]...)
				model.AddEvent(st, "info", "已从本机移除服务器 "+s.Name)
				return nil
			}
		}
		return errors.New("找不到该服务器")
	})
}

// EditServer can follow a peer to a new network address, but cannot transfer
// its grant to a different machine. Verify the original identity before saving.
func (m *Manager) EditServer(ctx context.Context, id, name, address string) error {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return errors.New("服务器名称请使用 1 到 64 个字符")
	}
	var before model.LinkedServer
	for _, server := range m.store.Snapshot().Servers {
		if server.ID == id {
			before = server
			break
		}
	}
	if before.ID == "" {
		return errors.New("找不到该服务器")
	}
	addr := before.Address
	if !before.Reverse {
		var err error
		addr, err = ops.PeerAddress(address)
		if err != nil {
			return err
		}
	}
	next := before
	next.Address, next.Name = addr, name
	if addr != before.Address {
		ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		status, _, err := m.call(ctx, next, http.MethodGet, "/api/overview", nil, "")
		if err != nil {
			return err
		}
		if status != http.StatusOK {
			return errors.New("尚未在新地址确认授权，连接信息未修改")
		}
	}
	return m.store.Update(func(st *model.State) error {
		for i, server := range st.Servers {
			if server.ID == id && server.Address == before.Address && server.Name == before.Name && server.Created == before.Created {
				st.Servers[i] = next
				model.AddEvent(st, "info", "已更新服务器连接 "+name)
				return nil
			}
		}
		return ops.ErrConflict
	})
}

// The group belongs to this controller, not the server's global identity.
func (m *Manager) Group(id, group string) error {
	group = strings.TrimSpace(group)
	if group != "" && !validName(group) {
		return errors.New("分组名称最多 64 个字符")
	}
	return m.store.Update(func(st *model.State) error {
		for i := range st.Servers {
			if st.Servers[i].ID == id {
				st.Servers[i].Group = group
				return nil
			}
		}
		return errors.New("未找到这台服务器")
	})
}

type operatorKey struct{}

func WithOperator(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, operatorKey{}, name)
}
func Operator(ctx context.Context) string { name, _ := ctx.Value(operatorKey{}).(string); return name }
