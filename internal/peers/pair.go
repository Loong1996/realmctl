package peers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/ops"
)

const (
	invitePrefix = "realmctl-v1."
	inviteLife   = 10 * time.Minute
)

type invitation struct {
	reverse bool
	role    string
	expires time.Time
}

type pairingOffer struct {
	SSHSession  bool   `json:"ssh_session,omitempty"`
	Address     string `json:"address"`
	Certificate []byte `json:"certificate"`
	Secret      string `json:"secret"`
}

type Invitation struct {
	Code    string `json:"code"`
	Expires string `json:"expires"`
}

func (m *Manager) expireLocked() {
	now := time.Now()
	for key, inv := range m.invites {
		if !now.Before(inv.expires) {
			delete(m.invites, key)
		}
	}
}

func (m *Manager) CancelInvites() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.invites)
}

func (m *Manager) Invite(address, role string) (Invitation, error) {
	return m.invite(address, role, false)
}

func (m *Manager) InviteReverse(address string) (Invitation, error) {
	return m.invite(address, Read, true)
}

func (m *Manager) invite(address, role string, reverse bool) (Invitation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.srv == nil {
		return Invitation{}, errors.New("请先开启本机的远程管理监听")
	}
	if role != Read && role != Manage {
		return Invitation{}, errors.New("请选择只读或管理权限")
	}
	if address == "" {
		address = m.srv.Addr
	}
	addr, err := ops.PeerAddress(address)
	if err != nil {
		return Invitation{}, err
	}
	m.expireLocked()
	if len(m.invites) >= 32 {
		return Invitation{}, errors.New("未使用的配对码过多，请先取消或等待过期")
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Invitation{}, err
	}
	secret := base64.RawURLEncoding.EncodeToString(raw[:])
	expires := time.Now().Add(inviteLife)
	m.invites[secret] = invitation{reverse, role, expires}
	data, err := json.Marshal(pairingOffer{
		Address: addr, Certificate: m.identity.Certificate[0], Secret: secret,
		SSHSession: !reverse && m.session != nil && addr == m.srv.Addr,
	})
	if err != nil {
		return Invitation{}, err
	}
	prefix := invitePrefix
	if reverse {
		prefix = reversePrefix
	}
	return Invitation{prefix + base64.RawURLEncoding.EncodeToString(data), model.Stamp(expires)}, nil
}

type claim struct {
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

type receipt struct {
	Name string `json:"name"`
	Role string `json:"role"`
}

// Pairing authorizes the key proven by the TLS handshake, not an ID supplied
// in the JSON payload. Redeeming the invitation and granting access are serialized.
func (m *Manager) accept(id string, client claim) (receipt, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireLocked()
	inv, ok := m.invites[client.Secret]
	if !ok || inv.reverse || m.srv == nil || !validName(client.Name) {
		return receipt{}, errors.New("配对码无效、已使用或已过期")
	}
	if id == fingerprint(m.identity.Certificate[0]) {
		return receipt{}, errors.New("不能将本机添加为自身的管理端")
	}
	err := m.store.Update(func(st *model.State) error {
		removeCallback(st, id)
		grant := model.Controller{ID: id, Name: client.Name, Role: inv.role, Created: model.Stamp(time.Now())}
		i := 0
		for i < len(st.Controllers) && st.Controllers[i].ID != id {
			i++
		}
		if i == len(st.Controllers) {
			st.Controllers = append(st.Controllers, grant)
		} else {
			st.Controllers[i] = grant
		}
		model.AddEvent(st, "info", fmt.Sprintf("已授权管理端 %s（%s）", client.Name, id[:12]))
		return nil
	})
	if err != nil {
		return receipt{}, err
	}
	m.stopCallbackLocked(id)
	delete(m.invites, client.Secret)
	hostname, _ := os.Hostname()
	return receipt{hostname, inv.role}, nil
}

func (m *Manager) Connect(ctx context.Context, code, alias string) (ServerView, error) {
	return m.ConnectSSH(ctx, code, alias, "")
}

func (m *Manager) ConnectSSH(ctx context.Context, code, alias, ssh string) (ServerView, error) {
	return m.connect(ctx, code, alias, ssh, false)
}

// ConnectManagedSSH is only for a local administrator's approved installation
// or adoption. Pasting an invitation can never authorize running a command.
func (m *Manager) ConnectManagedSSH(ctx context.Context, code, alias, ssh string) (ServerView, error) {
	return m.connect(ctx, code, alias, ssh, true)
}

func (m *Manager) connect(ctx context.Context, code, alias, ssh string, managed bool) (ServerView, error) {
	alias = strings.TrimSpace(alias)
	if alias != "" && !validName(alias) {
		return ServerView{}, errors.New("服务器名称请使用 1 到 64 个字符")
	}
	code = strings.TrimSpace(code)
	if len(code) > 8192 || !strings.HasPrefix(code, invitePrefix) {
		return ServerView{}, errors.New("请粘贴完整的 realmctl 配对码")
	}
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(code, invitePrefix))
	var offer pairingOffer
	if err != nil || json.Unmarshal(data, &offer) != nil || len(offer.Secret) != 43 || len(offer.Certificate) > 2048 {
		return ServerView{}, errors.New("配对码格式不正确")
	}
	address, err := ops.PeerAddress(offer.Address)
	if err != nil {
		return ServerView{}, err
	}
	server := model.LinkedServer{
		SSH: ssh, ID: fingerprint(offer.Certificate), Address: address, Certificate: offer.Certificate,
		SSHSession: managed && ssh != "" && offer.SSHSession,
	}
	hostname, _ := os.Hostname()
	if !validName(hostname) {
		hostname = "realmctl"
	}
	payload, _ := json.Marshal(claim{Name: hostname, Secret: offer.Secret})
	timeout := 12 * time.Second
	if managed {
		timeout = 40 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	status, raw, err := m.call(ctx, server, http.MethodPost, "/pair", bytes.NewReader(payload), "")
	if err != nil {
		return ServerView{}, err
	}
	var response receipt
	if status != http.StatusOK || json.Unmarshal(raw, &response) != nil || (response.Role != Read && response.Role != Manage) {
		return ServerView{}, errors.New("配对失败，请检查配对码是否已使用、撤销或过期")
	}
	if alias == "" {
		alias = response.Name
		if !validName(alias) {
			alias = address
		}
	}
	server.Name, server.Role, server.Created = alias, response.Role, model.Stamp(time.Now())
	err = m.store.Update(func(st *model.State) error {
		i := 0
		for i < len(st.Servers) && st.Servers[i].ID != server.ID {
			i++
		}
		if i == len(st.Servers) {
			st.Servers = append(st.Servers, server)
		} else {
			server.Group = st.Servers[i].Group
			st.Servers[i] = server
		}
		model.AddEvent(st, "info", "已连接服务器 "+alias)
		return nil
	})
	if err != nil {
		return ServerView{}, fmt.Errorf("对端授权已建立，本机保存失败，请在对端撤销后重试：%w", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.viewLocked(server), nil
}

// InvitationServer checks the public identity without redeeming the code.
// The TLS handshake and claim still perform the actual authorization.
func InvitationServer(code string) string {
	if len(code) > 8192 || !strings.HasPrefix(code, invitePrefix) {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(code, invitePrefix))
	var offer pairingOffer
	if err != nil || json.Unmarshal(raw, &offer) != nil || len(offer.Certificate) == 0 || len(offer.Certificate) > 2048 {
		return ""
	}
	return fingerprint(offer.Certificate)
}
