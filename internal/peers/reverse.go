package peers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/ops"
)

// In reverse mode the managed server initiates a bounded HTTPS long poll.
// Only the same, explicit realmctl operations as a direct pair can cross it.
// Operations are handed to a waiting authenticated peer once, never spooled
// for later execution or retried after a timeout.
const reversePrefix = "realmctl-return-v1."

type envelope struct {
	ID       string          `json:"id,omitempty"`
	Method   string          `json:"method,omitempty"`
	Path     string          `json:"path,omitempty"`
	Match    string          `json:"match,omitempty"`
	Operator string          `json:"operator,omitempty"`
	Body     json.RawMessage `json:"body,omitempty"`
	Code     int             `json:"code,omitempty"`
}
type dispatch struct {
	ctx     context.Context
	claimed chan struct{}
	until   time.Time
	peer    string
	request envelope
	result  chan envelope
}

func (m *Manager) queueLocked(id string) chan dispatch {
	if m.queues[id] == nil {
		m.queues[id] = make(chan dispatch)
	}
	return m.queues[id]
}
func (m *Manager) reverseCall(ctx context.Context, id, method, path string, body io.Reader, match string) (int, []byte, error) {
	if !wireOperation(method, path) {
		return 0, nil, errors.New("不支持该操作")
	}
	item := dispatch{ctx: ctx, claimed: make(chan struct{}), until: time.Now().Add(4 * time.Second), peer: id, result: make(chan envelope, 1), request: envelope{ID: model.NewToken(), Method: method, Path: path, Match: match, Operator: Operator(ctx)}}
	if body != nil {
		raw, err := io.ReadAll(io.LimitReader(body, (1<<20)+1))
		if err != nil || len(raw) > 1<<20 || len(raw) > 0 && !json.Valid(raw) {
			return 0, nil, errors.New("请求格式错误或超过上限")
		}
		if len(raw) > 0 {
			item.request.Body = raw
		}
	}
	m.mu.Lock()
	q := m.queueLocked(id)
	m.pending[item.request.ID] = item
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.pending, item.request.ID); m.mu.Unlock() }()
	// A poll from a disconnected session can briefly remain readable. Only
	// advertise the job ID until one authenticated poller claims it. Even if
	// a notification is lost the operation itself is released at most once.
	timer := time.NewTimer(time.Until(item.until))
	defer timer.Stop()
offer:
	for {
		select {
		case q <- item:
		case <-item.claimed:
			break offer
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		case <-timer.C:
			m.mu.Lock()
			select {
			case <-item.claimed:
				m.mu.Unlock()
				break offer
			default:
				delete(m.pending, item.request.ID)
				m.mu.Unlock()
				return 0, nil, errors.New("被控端尚未连入或正忙，请检查主动连接和授权")
			}
		}
	}
	select {
	case <-ctx.Done():
		return 0, nil, errors.New("等待被控端应答超时")
	case res := <-item.result:
		return res.Code, res.Body, nil
	}
}

func (m *Manager) nextReverse(w http.ResponseWriter, r *http.Request, id string) {
	st := m.store.Snapshot()
	permitted := false
	for _, s := range st.Servers {
		if s.ID == id && s.Reverse {
			permitted = true
			break
		}
	}
	if !permitted || st.Settings.PeerListen == "" {
		fail(w, 403, "没有反向连接授权")
		return
	}
	var answer envelope
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, (8<<20)+4096)).Decode(&answer) != nil {
		fail(w, 400, "无效的应答")
		return
	}
	m.mu.Lock()
	if item, ok := m.pending[answer.ID]; ok && item.peer == id && answer.Code >= 200 && answer.Code < 600 && !(answer.Code >= 300 && answer.Code < 400) && len(answer.Body) > 0 {
		select {
		case item.result <- answer:
		default:
		}
	}
	q := m.queueLocked(id)
	m.mu.Unlock()
	select {
	case <-r.Context().Done():
		return
	case <-time.After(15 * time.Second):
		reply(w, 200, envelope{})
	case item := <-q:
		// Re-check after waiting: an old poll must not drain commands after
		// forgetting the pairing or changing to another transport.
		for _, s := range m.store.Snapshot().Servers {
			if s.ID == id && s.Reverse {
				reply(w, 200, envelope{ID: item.request.ID})
				return
			}
		}
		fail(w, 403, "该连接已移除")
	}
}

func (m *Manager) claimReverse(w http.ResponseWriter, r *http.Request, id string) {
	var offer envelope
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&offer) != nil || offer.ID == "" {
		fail(w, 400, "无效的请求编号")
		return
	}
	st := m.store.Snapshot()
	authorized := false
	for _, s := range st.Servers {
		if s.ID == id && s.Reverse {
			authorized = true
			break
		}
	}
	if !authorized || st.Settings.PeerListen == "" {
		fail(w, 403, "没有反向连接授权")
		return
	}
	m.mu.Lock()
	item, ok := m.pending[offer.ID]
	if !ok || item.peer != id || item.ctx.Err() != nil || !time.Now().Before(item.until) {
		m.mu.Unlock()
		fail(w, 404, "请求已过期")
		return
	}
	select {
	case <-item.claimed:
		m.mu.Unlock()
		fail(w, 409, "请求已领取")
		return
	default:
		close(item.claimed)
	}
	m.mu.Unlock()
	reply(w, 200, item.request)
}

func (m *Manager) acceptReverse(w http.ResponseWriter, r *http.Request, id string) {
	var in struct{ Name, Secret, Role string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in) != nil || !validName(in.Name) || (in.Role != Read && in.Role != Manage) {
		fail(w, 400, "反向配对请求无效")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.expireLocked()
	inv, ok := m.invites[in.Secret]
	if !ok || !inv.reverse || m.srv == nil || id == fingerprint(m.identity.Certificate[0]) {
		fail(w, 403, "反向配对码无效或已过期")
		return
	}
	server := model.LinkedServer{ID: id, Name: in.Name, Address: "主动连入", Reverse: true, Certificate: r.TLS.PeerCertificates[0].Raw, Role: in.Role, Created: model.Stamp(time.Now())}
	err := m.store.Update(func(st *model.State) error {
		for i, s := range st.Servers {
			if s.ID == id {
				if !s.Reverse {
					return errors.New("已存在直接连接，请先移除该连接")
				}
				server.Group = s.Group
				st.Servers[i] = server
				return nil
			}
		}
		st.Servers = append(st.Servers, server)
		model.AddEvent(st, "info", "已接收主动连入的服务器 "+server.Name)
		return nil
	})
	if err != nil {
		fail(w, 409, err.Error())
		return
	}
	delete(m.invites, in.Secret)
	reply(w, 200, receipt{Name: LocalLabel(m.store.Snapshot().LocalName), Role: in.Role})
}

// JoinReverse is run by the managed host. It pins the controller's identity
// and grants only the role the local owner chose, independently of the offer.
func (m *Manager) JoinReverse(ctx context.Context, code, role, name string) error {
	code = strings.TrimSpace(code)
	if len(code) > 8192 || !strings.HasPrefix(code, reversePrefix) || (role != Manage && role != Read) {
		return errors.New("请填写管理端生成的反向配对码并选择权限")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(code, reversePrefix))
	var offer pairingOffer
	if err != nil || json.Unmarshal(raw, &offer) != nil || len(offer.Secret) != 43 || len(offer.Certificate) > 2048 {
		return errors.New("反向配对码格式错误")
	}
	addr, err := ops.PeerAddress(offer.Address)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	st := m.store.Snapshot()
	if name == "" {
		name = LocalLabel(st.LocalName)
	}
	if !validName(name) {
		return errors.New("请检查服务器名称")
	}
	remote := model.LinkedServer{ID: fingerprint(offer.Certificate), Address: addr, Certificate: offer.Certificate, Created: model.Stamp(time.Now())}
	for _, c := range st.Controllers {
		if c.ID == remote.ID && !c.Reverse {
			return errors.New("已授权同一管理端直接连接，请先核对原有授权")
		}
	}
	payload, _ := json.Marshal(map[string]string{"Name": name, "Role": role, "Secret": offer.Secret})
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	status, data, err := m.call(ctx, remote, "POST", "/reverse/accept", bytes.NewReader(payload), "")
	if err != nil {
		return err
	}
	var info receipt
	if status != 200 || json.Unmarshal(data, &info) != nil {
		return errors.New("反向配对失败，请核实配对码及原有连接")
	}
	remote.Name = info.Name
	if !validName(remote.Name) {
		remote.Name = addr
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	err = m.store.Update(func(st *model.State) error {
		for i, c := range st.Controllers {
			if c.ID != remote.ID {
				continue
			}
			if !c.Reverse {
				return errors.New("已存在直接授权")
			}
			st.Controllers = append(st.Controllers[:i], st.Controllers[i+1:]...)
			break
		}
		removeCallback(st, remote.ID)
		st.Controllers = append(st.Controllers, model.Controller{ID: remote.ID, Name: remote.Name, Role: role, Created: remote.Created, Reverse: true})
		st.Callbacks = append(st.Callbacks, remote)
		model.AddEvent(st, "info", "已授权并主动连接管理端 "+remote.Name)
		return nil
	})
	if err == nil {
		m.stopCallbackLocked(remote.ID)
		m.restoreCallbacksLocked()
	}
	return err
}
func removeCallback(st *model.State, id string) {
	for i, s := range st.Callbacks {
		if s.ID == id {
			st.Callbacks = append(st.Callbacks[:i], st.Callbacks[i+1:]...)
			return
		}
	}
}
func (m *Manager) stopCallbackLocked(id string) {
	if cancel := m.callbacks[id]; cancel != nil {
		cancel()
		delete(m.callbacks, id)
	}
}
func (m *Manager) restoreCallbacksLocked() {
	if m.closed {
		return
	}
	st := m.store.Snapshot()
	for _, remote := range st.Callbacks {
		if m.callbacks[remote.ID] != nil {
			continue
		}
		for _, c := range st.Controllers {
			if c.ID == remote.ID && c.Reverse && fingerprint(remote.Certificate) == remote.ID {
				ctx, cancel := context.WithCancel(context.Background())
				m.callbacks[remote.ID] = cancel
				go m.poll(ctx, remote)
				break
			}
		}
	}
}

type operationResponse struct {
	header http.Header
	bytes.Buffer
	code int
}

func (o *operationResponse) Header() http.Header  { return o.header }
func (o *operationResponse) WriteHeader(code int) { o.code = code }

func (m *Manager) poll(ctx context.Context, remote model.LinkedServer) {
	var response envelope
	backoff := time.Second
	for ctx.Err() == nil {
		buf, _ := json.Marshal(response)
		deadline, cancel := context.WithTimeout(ctx, 29*time.Second)
		status, data, err := m.call(deadline, remote, "POST", "/reverse/next", bytes.NewReader(buf), "")
		cancel()
		response = envelope{}
		var task envelope
		if err != nil || status != 200 || json.Unmarshal(data, &task) != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			backoff = min(backoff*2, 30*time.Second)
			continue
		}
		backoff = time.Second
		if task.ID == "" || len(task.ID) > 128 {
			continue
		}
		id := task.ID
		offer, _ := json.Marshal(envelope{ID: id})
		claimCtx, end := context.WithTimeout(ctx, 6*time.Second)
		status, data, err = m.call(claimCtx, remote, http.MethodPost, "/reverse/claim", bytes.NewReader(offer), "")
		end()
		task = envelope{}
		if err != nil || status != 200 || ctx.Err() != nil || json.Unmarshal(data, &task) != nil || task.ID != id {
			continue
		}
		if len(task.ID) > 128 || len(task.Match) > 100 || len(task.Body) > 1<<20 || !wireOperation(task.Method, task.Path) {
			continue
		}
		req := &http.Request{Method: task.Method, URL: &url.URL{Path: task.Path}, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(task.Body))}
		req.Header.Set("If-Match", task.Match)
		req.Header.Set("X-Realmctl-Operator", task.Operator)
		rec := &operationResponse{header: http.Header{}, code: 200}
		m.serveOperation(rec, req.WithContext(ctx), remote.ID, true)
		response = envelope{ID: task.ID, Code: rec.code, Body: rec.Bytes()}
		if !json.Valid(response.Body) || len(response.Body) > 8<<20 {
			response.Code = 502
			response.Body = json.RawMessage(`{"error":"无效的服务响应"}`)
		}
	}
}
