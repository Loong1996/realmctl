package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
	"realmctl/internal/resolve"
	"realmctl/internal/version"
)

// NodeSummary is deliberately flat and contains no peer directories,
// credentials or other delegation data. Every server contributes its own
// snapshot; no second-hop management calls are made.
type NodeSummary struct {
	Reserved             []int                   `json:"reserved_ports,omitempty"`
	FailedPorts          []int                   `json:"failed_ports,omitempty"`
	ReloadMode           string                  `json:"reload_mode,omitempty"`
	WorkerCount          int                     `json:"worker_count,omitempty"`
	StorageWarning       string                  `json:"storage_warning,omitempty"`
	SupportsTraffic      bool                    `json:"supports_traffic_policy,omitempty"`
	SupportsTransactions bool                    `json:"supports_rule_transactions,omitempty"`
	Hostname             string                  `json:"hostname"`
	Version              string                  `json:"version"`
	Role                 string                  `json:"role"`
	Revision             string                  `json:"revision"`
	EntryHost            string                  `json:"entry_host"`
	RealmRunning         bool                    `json:"realm_running"`
	RealmError           string                  `json:"realm_error"`
	FirewallError        string                  `json:"firewall_error"`
	Firewall             string                  `json:"firewall"`
	Sync                 string                  `json:"last_sync"`
	Rules                []model.Rule            `json:"rules"`
	Targets              map[string]model.Target `json:"targets,omitempty"`
	Live                 meter.Live              `json:"live"`
}
type fleetNode struct {
	NodeSummary
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Via     string `json:"via"`
	Group   string `json:"group"`
	Online  bool   `json:"online"`
	Error   string `json:"error,omitempty"`
	Checked string `json:"checked"`
}
type frame struct {
	Session model.Operator `json:"session"`
	At      string         `json:"at"`
	Servers []fleetNode    `json:"servers"`
	Alerts  []Alert        `json:"alerts"`
}
type fleetCache struct {
	mu      sync.Mutex
	entries map[string]*peerSample
}
type peerSample struct {
	updated time.Time
	node    fleetNode
	done    chan struct{}
}

func (s *Server) summary(role string) NodeSummary {
	st := s.Engine.Store.Snapshot()
	status := s.Engine.Status()
	host, _ := os.Hostname()
	return NodeSummary{
		Reserved:    ops.SystemPorts(st),
		FailedPorts: status.Reload.Failed, ReloadMode: status.Reload.Mode, WorkerCount: status.Reload.Workers,
		StorageWarning: s.storageWarning(), SupportsTraffic: true, SupportsTransactions: true, Hostname: host, Version: version.Current(), Role: role, Revision: ops.ConfigRevision(st),
		EntryHost: st.Settings.EntryHost, RealmRunning: status.RealmRunning, RealmError: status.RealmError,
		FirewallError: status.FirewallError, Firewall: status.FirewallBackend, Sync: status.LastSync,
		Rules: st.Rules, Targets: st.Targets, Live: s.metrics.Snapshot()}
}
func (s *Server) snapshot(w http.ResponseWriter, r *http.Request) {
	role := operator(r).Role
	if caller, ok := peers.Caller(r.Context()); ok {
		role = caller.Role
	}
	writeJSON(w, 200, s.summary(role))
}

func via(peer model.LinkedServer) string {
	if peer.SSH != "" {
		return "SSH"
	}
	if peer.Reverse {
		return "反向"
	}
	return "mTLS"
}
func (s *Server) samplePeer(ctx context.Context, peer model.LinkedServer, force bool) fleetNode {
	base := fleetNode{ID: peer.ID, Name: peer.Name, Address: peer.Address, Group: peer.Group, Via: via(peer), Checked: model.Stamp(time.Now())}
	key := peer.ID + "|" + peer.Address + "|" + peer.SSH + "|" + peer.Created
	cache := &s.fleetCache
	cache.mu.Lock()
	if cache.entries == nil {
		cache.entries = map[string]*peerSample{}
	}
	prev := cache.entries[key]
	if prev != nil && (prev.done != nil || !force && time.Since(prev.updated) < 3*time.Second) {
		done := prev.done
		cache.mu.Unlock()
		if done != nil {
			select {
			case <-done:
			case <-ctx.Done():
				base.Error = "等待更新超时"
				return base
			}
		}
		cache.mu.Lock()
		base.NodeSummary, base.Online, base.Error, base.Checked = prev.node.NodeSummary, prev.node.Online, prev.node.Error, prev.node.Checked
		cache.mu.Unlock()
		return base
	}
	if len(cache.entries) >= 512 {
		for k, p := range cache.entries {
			if p.done == nil {
				delete(cache.entries, k)
				break
			}
		}
	}
	pending := &peerSample{done: make(chan struct{})}
	cache.entries[key] = pending
	cache.mu.Unlock()
	status, raw, err := s.Peers.Read(ctx, peer, "/api/snapshot")
	switch {
	case err != nil:
		base.Error = err.Error()
	case status == 403:
		base.Error = "对端已撤销授权"
	case status == 404:
		base.Error = "请升级被控端以查看全局状态"
	case status != 200 || json.Unmarshal(raw, &base.NodeSummary) != nil || base.Revision == "" || (base.Role != "read" && base.Role != "manage"):
		base.NodeSummary = NodeSummary{}
		base.Error = "未收到有效的状态"
	default:
		base.Online = true
	}
	base.Checked = model.Stamp(time.Now())
	cache.mu.Lock()
	pending.node = base
	pending.updated = time.Now()
	close(pending.done)
	pending.done = nil
	if ctx.Err() != nil {
		delete(cache.entries, key)
	}
	cache.mu.Unlock()
	return base
}
func (s *Server) fleetView(parent context.Context, who account, force bool) frame {
	return s.visibleFrame(parent, who, force, "")
}

// A device page needs one live status, even if the account can administer
// hundreds of peers. Apply the filter before any remote sampling or SSH dial.
func (s *Server) visibleFrame(parent context.Context, who account, force bool, only string) frame {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	who.Hash = ""
	result := frame{Session: who.Operator, At: model.Stamp(time.Now()), Servers: []fleetNode{}, Alerts: []Alert{}}
	st := s.Engine.Store.Snapshot()
	if (only == "" || only == "local") && who.sees("") {
		own := s.summary(who.Role)
		result.Servers = append(result.Servers, fleetNode{NodeSummary: own, ID: "local", Name: peers.LocalLabel(st.LocalName), Via: "本机", Online: true, Checked: result.At})
	}
	type task struct {
		idx  int
		peer model.LinkedServer
	}
	var queue []task
	for _, peer := range st.Servers {
		if only != "" && peer.ID != only || !who.sees(peer.ID) {
			continue
		}
		queue = append(queue, task{len(result.Servers), peer})
		result.Servers = append(result.Servers, fleetNode{})
	}
	var wg sync.WaitGroup
	ch := make(chan task, len(queue))
	for _, job := range queue {
		ch <- job
	}
	close(ch)
	for i := 0; i < min(12, len(queue)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range ch {
				n := s.samplePeer(ctx, job.peer, force)
				if who.Role == "read" && n.Online {
					n.Role = "read"
				}
				if who.Role == "operate" && n.Role == "manage" {
					n.Role = "operate"
				}
				result.Servers[job.idx] = n
			}
		}()
	}
	wg.Wait()
	if parent.Err() == nil {
		s.alarms.observe(result.Servers)
		result.Alerts = s.alarms.list(who)
	}
	return result
}

func (s *Server) fleet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.fleetView(r.Context(), operator(r), r.URL.Query().Get("refresh") == "1"))
}

func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	only := r.URL.Query().Get("server")
	if r.URL.RawQuery != "" && (only != "local" && !configTag.MatchString(only) || len(r.URL.Query()["server"]) != 1) {
		writeErr(w, 400, "请选择有效的服务器")
		return
	}
	if only != "" && !operator(r).sees(only) {
		writeErr(w, 403, "没有权限读取这台服务器")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, 500, "此连接不支持实时更新")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	ctx, cancel := context.WithTimeout(r.Context(), 42*time.Second)
	defer cancel()
	tick := time.NewTicker(4 * time.Second)
	defer tick.Stop()
	for {
		who, ok := s.identify(bearer(r))
		if !ok {
			return
		}
		if only != "" && !who.sees(only) {
			return
		}
		frame := s.visibleFrame(ctx, who, false, only)
		if only != "" {
			for i := range frame.Servers {
				// The device page already has the initial rule and target
				// definitions. It consumes just the revision and live data.
				row := &frame.Servers[i]
				row.Rules = nil
				row.Targets = nil
				row.Live.Targets = nil
				row.Live.Interfaces = nil
			}
		}
		if ctx.Err() != nil {
			return
		}
		// Recheck access after waiting on peers, before a frame is released.
		current, ok := s.identify(bearer(r))
		if !ok || !sameAccount(who, current) {
			return
		}
		raw, err := json.Marshal(frame)
		if err != nil {
			return
		}
		if _, err = fmt.Fprintf(w, "data: %s\n\n", raw); err != nil {
			return
		}
		flusher.Flush()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func sameAccount(a, b account) bool {
	return a.ID == b.ID && a.Role == b.Role && a.Approve == b.Approve && a.Name == b.Name && strings.Join(a.Servers, ",") == strings.Join(b.Servers, ",")
}

func (s *Server) traffic(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.metrics.Report(r.PathValue("id")))
}

// Check only an existing enabled destination on the selected host. No user-
// supplied addresses, port ranges, protocol payloads or arbitrary URLs.
func (s *Server) checkRule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if readTargetBody(w, r, &in) != nil || in.ID == "" {
		writeErr(w, 400, "请选择已保存的转发")
		return
	}
	st := s.Engine.Store.Snapshot()
	if expected(r) == "" || ops.CheckRule(&st, in.ID, expected(r)) != nil {
		writeChangeError(w, ops.ErrConflict)
		return
	}
	for _, rule := range st.Rules {
		if rule.ID != in.ID {
			continue
		}
		if !rule.Enabled {
			writeErr(w, 400, "请先启用这条规则")
			return
		}
		if !rule.TCP {
			writeJSON(w, 200, map[string]string{"status": "unknown", "message": "UDP 无握手，请结合双向流量和实际应用判断"})
			return
		}
		select {
		case s.checks <- struct{}{}:
			defer func() { <-s.checks }()
		default:
			writeErr(w, 429, "检查进行中，请稍后重试")
			return
		}
		started := time.Now()
		ctx, cancel := context.WithTimeout(r.Context(), 3500*time.Millisecond)
		defer cancel()
		ips, err := resolve.Lookup(ctx, rule.RemoteHost, st.Settings.Nameservers)
		if err != nil || len(ips) == 0 {
			writeJSON(w, 200, map[string]string{"status": "dns", "message": "在转发服务器上解析目标失败"})
			return
		}
		var d net.Dialer
		conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ips[0], strconv.Itoa(rule.RemotePort)))
		report := map[string]any{"at": model.Stamp(time.Now()), "ms": time.Since(started).Milliseconds(), "status": "ok", "message": "目标 TCP 握手成功"}
		if err != nil {
			report["status"] = "failed"
			report["message"] = "目标 TCP 连接失败"
			if errors.Is(err, context.DeadlineExceeded) {
				report["message"] = "目标 TCP 连接超时"
			}
		} else {
			_ = conn.Close()
		}
		writeJSON(w, 200, report)
		return
	}
	writeErr(w, 404, "转发已移除")
}

// Monitor is owned by serve, not by a browser session. Local traffic is
// sampled continuously. Polling remote peers in the background is opt-in.
func (s *Server) Monitor(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	last := time.Time{}
	var checkedDirectory time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		s.Engine.SampleTraffic(ctx)
		st := s.Engine.Store.Snapshot()
		if time.Since(checkedDirectory) >= time.Minute {
			s.alarms.retainServers(st.Servers)
			checkedDirectory = time.Now()
		}
		status := s.Engine.Status()
		if status.LastSync != "" {
			if st.Settings.Monitor && time.Since(last) >= 30*time.Second {
				last = time.Now()
				if s.background.TryLock() {
					go func() {
						defer s.background.Unlock()
						s.fleetView(ctx, account{model.Operator{ID: "owner", Role: "admin"}}, false)
					}()
				}
			} else {
				n := s.summary("admin")
				s.alarms.observe([]fleetNode{{ID: "local", Name: peers.LocalLabel(st.LocalName), Online: true, NodeSummary: n}})
			}
		}
		select {
		case <-ctx.Done():
			s.background.Lock()
			s.background.Unlock()
			return
		case <-ticker.C:
		}
	}
}

func (cache *fleetCache) invalidate(id string) {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	for key := range cache.entries {
		if strings.HasPrefix(key, id+"|") {
			delete(cache.entries, key)
		}
	}
}
