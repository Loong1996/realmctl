package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
)

const v1Root = "/api/v1"

type connectorState struct {
	Connected bool   `json:"connected"`
	At        string `json:"checked_at"`
	Problem   string `json:"problem,omitempty"`
}
type quota struct {
	active, requests int
	since            time.Time
}
type appRuntime struct {
	lastAuditError time.Time
	originMu       sync.RWMutex
	origin         string
	mu             sync.Mutex
	counters       map[string]*quota
	signals        map[string]chan struct{}
	connectors     map[string]connectorState
	total          int
	client         *http.Client
}

func newAppRuntime() *appRuntime {
	return &appRuntime{client: integration.OutboundClient(), origin: "http://" + model.ControlListen, counters: map[string]*quota{}, signals: map[string]chan struct{}{}, connectors: map[string]connectorState{}}
}
func (a *appRuntime) connectorInfo(id string) *connectorState {
	a.mu.Lock()
	defer a.mu.Unlock()
	status := a.connectors[id]
	return &status
}
func (a *appRuntime) invalidate(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ch := a.signals[id]; ch != nil {
		close(ch)
		delete(a.signals, id)
	}
	delete(a.connectors, id)
}
func (a *appRuntime) signal(id string) <-chan struct{} {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.signals[id] == nil {
		a.signals[id] = make(chan struct{})
	}
	return a.signals[id]
}
func (a *appRuntime) admit(id string) (func(), bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	q := a.counters[id]
	if q == nil {
		for k, v := range a.counters {
			if v.active == 0 && now.Sub(v.since) >= time.Minute {
				delete(a.counters, k)
			}
		}
		if len(a.counters) >= 512 {
			return nil, false
		}
		q = &quota{since: now}
		a.counters[id] = q
	}
	if now.Sub(q.since) >= time.Minute {
		q.requests = 0
		q.since = now
	}
	if q.active >= 12 || q.requests >= 360 || a.total >= 96 {
		return nil, false
	}
	q.active++
	q.requests++
	a.total++
	return func() { a.mu.Lock(); q.active--; a.total--; a.mu.Unlock() }, true
}

type externalRequest struct {
	extra  map[string]any
	server *Server
	app    integration.Principal
	w      http.ResponseWriter
	r      *http.Request
	audit  integration.Audit
	valid  func() bool
}

func (v *externalRequest) send(status int, payload any) {
	if !v.valid() {
		v.fail(401, "invalid_token")
		return
	}
	v.audit.Code = status
	writeJSON(v.w, status, payload)
}
func (v *externalRequest) fail(status int, code string) {
	v.audit.Code = status
	v.audit.Result = code
	w := v.w
	if status == 401 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="realmctl"`)
	}
	if status == 429 {
		w.Header().Set("Retry-After", "60")
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	out := map[string]any{"type": "about:blank", "title": http.StatusText(status), "status": status, "code": code, "request_id": v.audit.Request}
	if v.extra != nil {
		out["usage"] = v.extra
	}
	if v.audit.Operation != "" {
		out["operation_id"] = v.audit.Operation
	}
	_ = json.NewEncoder(w).Encode(out)
}
func (v *externalRequest) method(allow string) {
	v.w.Header().Set("Allow", allow)
	v.fail(405, "unsupported_method")
}
func (s *Server) apiOrigin() string {
	s.portal.originMu.RLock()
	defer s.portal.originMu.RUnlock()
	return s.portal.origin
}
func (s *Server) apiAudience() string { return s.apiOrigin() + v1Root }
func (s *Server) external(w http.ResponseWriter, r *http.Request) {
	var p integration.Principal
	secret, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if ok && len(r.Header.Values("Authorization")) == 1 && len(r.Header.Values("X-Realmctl-Token")) == 0 {
		p, _ = s.apps.Read().Authenticate(secret, s.apiAudience(), time.Now())
	}
	valid := func() bool {
		next, ok := s.apps.Read().Authenticate(secret, s.apiAudience(), time.Now())
		if !ok || next.Generation != p.Generation {
			return false
		}
		if p.Subject == "owner" {
			return true
		}
		st := s.Engine.Store.Snapshot()
		return next.SubjectValid(st) && next.UserVersion == subjectVersion(st, p.Subject)
	}
	s.dispatch(w, r, p, valid)
}

// Connectors enter the same dispatcher with their own identity and a bounded
// set of typed requests. They cannot select arbitrary HTTP paths or headers.
func (s *Server) dispatch(w http.ResponseWriter, r *http.Request, p integration.Principal, valid func() bool) {
	start := time.Now()
	reqID := integration.Random(12)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Request-ID", reqID)
	v := &externalRequest{server: s, app: p, w: w, r: r, valid: valid, audit: integration.Audit{Request: reqID, App: p.ID, Subject: p.Subject, Key: p.KeyID, Action: "v1.request", Code: 500}}
	if s.apps.Err() != nil || s.flows.Err() != nil {
		v.fail(503, "registry_unavailable")
		return
	}
	if p.ID == "" || !valid() {
		// The optional integration listener may sit behind a reverse proxy.
		// A burst of invalid credentials must not lock out valid grants
		// arriving from that same TCP peer.
		if s.invalidApps.Blocked(r, 60) {
			v.fail(429, "rate_limited")
			return
		}
		s.invalidApps.Failed(r)
		v.fail(401, "invalid_token")
		return
	}
	defer func() {
		s.writes.record(p.ID, v.audit.Code)
		v.audit.Duration = time.Since(start).Milliseconds()
		if err := s.apps.Record(v.audit); err != nil {
			s.portal.mu.Lock()
			if time.Since(s.portal.lastAuditError) > time.Minute {
				s.portal.lastAuditError = time.Now()
				log.Print("写入第三方应用审计失败")
			}
			s.portal.mu.Unlock()
		}
	}()
	release, ok := s.portal.admit(p.ID)
	if !ok {
		v.fail(429, "rate_limited")
		return
	}
	defer release()
	if !strings.HasPrefix(r.URL.Path, v1Root+"/") || r.URL.RawPath != "" || r.URL.RawQuery != "" && !pagedRead(r) || r.URL.IsAbs() || r.Header.Get("Origin") != "" {
		v.fail(400, "unsupported_request")
		return
	}
	deadline := p.LimitDeadline(start.Add(54 * time.Second))
	if p.Source == "oauth" && p.TokenExpires.Before(deadline) {
		deadline = p.TokenExpires
	}
	ctx, cancel := context.WithDeadline(appContext(r.Context(), p), deadline)
	defer cancel()
	v.r = r.WithContext(ctx)
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, v1Root+"/"), "/")
	if r.URL.RawQuery != "" {
		if _, ok := v.page(); !ok {
			return
		}
	}
	if v.healthRoute(parts) || v.workflowRoute(parts) {
		return
	}
	switch {
	case len(parts) == 1:
		if r.Method != "GET" {
			v.method("GET")
			return
		}
		switch parts[0] {
		case "events":
			v.audit.Action = "events"
			if !slices.Contains(p.Scopes, "events:read") {
				v.fail(403, "scope_denied")
				return
			}
			page, ok := v.page()
			if !ok {
				return
			}
			since, err := time.Parse(time.RFC3339Nano, page.Since)
			if page.Since != "" && err != nil {
				v.fail(400, "invalid_since")
				return
			}
			s.feed.watch(p, time.Now())
			out := pageOf(s.recentEvents(p, since), page)
			out["stream_id"] = s.feed.epoch
			v.send(200, out)
		case "usage":
			v.usage()
		case "capabilities":
			v.audit.Action = "capabilities"
			capabilities := map[string]any{
				"version": "v1", "api_revision": "1.3.0",
				"app_id": p.ID, "tenant": p.Tenant, "scopes": p.Scopes,
				"receipt_ttl_seconds": int(integration.Retention.Seconds()), "max_batch_size": 128,
				"features": []string{
					"business_profiles", "granular_grants", "port_pools", "pagination", "paths",
					"proposals", "receipts", "usage", "health", "test-points", "events",
				},
			}
			switch {
			case p.Source == "oauth":
				// Report the actual access token, even for permanent clients.
				capabilities["expires_at"] = p.TokenExpires.UTC()
			case p.Permanent:
				capabilities["permanent"], capabilities["expires_at"] = true, nil
			default:
				capabilities["expires_at"] = p.Expires.UTC()
			}
			v.send(200, capabilities)
		case "servers", "alerts", "stream":
			v.audit.Action = parts[0]
			v.fleet(parts[0])
		default:
			v.fail(404, "not_found")
		}
		return
	case len(parts) == 2 && parts[0] == "operations":
		v.audit.Action = "operation"
		if r.Method != "GET" {
			v.method("GET")
			return
		}
		v.operation(parts[1])
		return
	case len(parts) >= 2 && len(parts) <= 4 && parts[0] == "servers":
		g, ok := p.Grant(parts[1])
		if !ok || !integration.ServerID.MatchString(parts[1]) || !s.flows.Read().Enabled(g) {
			v.fail(404, "not_found")
			return
		}
		v.audit.Server = g.Server
		if len(parts) == 2 {
			v.device(g, "detail")
			return
		}
		if len(parts) == 3 && (parts[2] == "permissions" || parts[2] == "ports") {
			v.device(g, parts[2])
			return
		}
		switch parts[2] {
		case "metrics":
			if len(parts) != 3 {
				break
			}
			if r.Method != "GET" {
				v.method("GET")
				return
			}
			v.audit.Action = "metrics"
			if !g.Has("metrics:read") {
				v.fail(403, "scope_denied")
				return
			}
			n, _, ok := v.node(g)
			if !ok {
				return
			}
			out := projectMetrics(p, scoped(s.flows.Read(), p, g, n), n)
			v.send(200, out)
			return
		case "rules", "changes":
			v.rules(g, parts[2:])
			return
		}
	}
	v.fail(404, "not_found")
}

func (v *externalRequest) node(g integration.Grant) (NodeSummary, model.LinkedServer, bool) {
	node, peer, code := v.server.loadNode(v.r.Context(), g.Server)
	if code != 200 {
		v.fail(code, "server_unavailable")
		return node, peer, false
	}
	if !v.valid() {
		v.fail(401, "invalid_token")
		return node, peer, false
	}
	return node, peer, true
}

func projectRule(p integration.Principal, g integration.Grant, n NodeSummary, r model.Rule) map[string]any {
	write := n.SupportsTransactions && n.Role == "manage" && bound(p.Entry, g, r)
	protocols := []string{}
	if r.TCP {
		protocols = append(protocols, "tcp")
	}
	if r.UDP {
		protocols = append(protocols, "udp")
	}
	out := map[string]any{"id": r.ID, "name": r.Name, "listen_port": r.ListenPort, "protocols": protocols, "enabled": r.Enabled, "can_toggle": write && g.Allows(r.ID, "rules:toggle"), "can_edit": write && g.Allows(r.ID, "rules:write")}
	if g.Has("targets:read") {
		out["listen_addr"] = r.ListenAddr
		out["target"] = map[string]any{"host": r.RemoteHost, "port": r.RemotePort}
	}
	return out
}
func visibleVersion(p integration.Principal, g integration.Grant, n NodeSummary) string {
	rows := []map[string]any{}
	for _, r := range n.Rules {
		if g.Sees(r.ID) && bound(p.Entry, g, r) {
			rows = append(rows, projectRule(p, g, n, r))
		}
	}
	raw, _ := json.Marshal(rows)
	return integration.Digest(string(raw))
}
func alertKind(n fleetNode, g integration.Grant, p integration.Principal) string {
	switch {
	case !n.Online:
		return "offline"
	case n.FirewallError != "":
		return "firewall"
	case n.RealmError != "":
		return "realm"
	case n.Live.Problem != "":
		return "meter"
	}
	if g.Has("rules:read") && n.Sync != "" {
		for _, r := range n.Rules {
			if r.Enabled && !n.Live.Rules[r.ID].Paused && g.Sees(r.ID) && bound(p.Entry, g, r) && (!n.RealmRunning || n.Live.Rules[r.ID].Listen == "missing") {
				return "listener"
			}
		}
	}
	return quotaAlert(n, g, p)
}
func (v *externalRequest) fleet(kind string) {
	scope := map[string]string{"servers": "servers:read", "stream": "events:read", "alerts": "alerts:read"}[kind]
	p := v.app
	var ids []string
	for _, row := range p.Grants {
		if g, ok := p.Grant(row.Server); ok && g.Has(scope) && v.server.flows.Read().Enabled(g) {
			ids = append(ids, row.Server)
		}
	}
	if len(ids) == 0 {
		v.fail(403, "scope_denied")
		return
	}
	ctx, cancel := context.WithTimeout(v.r.Context(), 42*time.Second)
	defer cancel()
	var page map[string]any
	if kind == "servers" && v.r.URL.RawQuery != "" {
		// Preserve the directory order of the legacy unpaged response. Never
		// open an SSH session to a device outside the requested page.
		ordered := make([]string, 0, len(ids))
		if slices.Contains(ids, "local") {
			ordered = append(ordered, "local")
		}
		for _, peer := range v.server.Engine.Store.Snapshot().Servers {
			if slices.Contains(ids, peer.ID) {
				ordered = append(ordered, peer.ID)
			}
		}
		q, _ := v.page()
		page = pageOf(ordered, q)
		ids = page["items"].([]string)
		if len(ids) == 0 {
			v.send(200, page)
			return
		}
	}
	viewer := account{model.Operator{Role: "manage", Servers: ids}}
	sig := v.server.portal.signal(p.ID)
	started := false
	for {
		if !v.valid() {
			if !started {
				v.fail(401, "invalid_token")
			}
			return
		}
		f := v.server.fleetView(ctx, viewer, true)
		if ctx.Err() != nil || !v.valid() {
			if !started {
				v.fail(503, "stream_interrupted")
			}
			return
		}
		items := []map[string]any{}
		for _, n := range f.Servers {
			g, ok := p.Grant(n.ID)
			if !ok || !g.Has(scope) || !v.server.flows.Read().Enabled(g) {
				continue
			}
			g = scoped(v.server.flows.Read(), p, g, n.NodeSummary)
			if kind == "alerts" {
				if code := alertKind(n, g, p); code != "" {
					level := "error"
					if code == "quota_warning" {
						level = "warning"
					}
					items = append(items, map[string]any{"server_id": n.ID, "kind": code, "level": level, "at": f.At})
				}
				continue
			}
			row := map[string]any{"id": n.ID, "name": n.Name, "online": n.Online}
			if n.Online {
				row["realm_running"] = n.RealmRunning
				if kind == "stream" && g.Has("metrics:read") {
					row["metrics"] = projectMetrics(p, g, n.NodeSummary)
				}
				if g.Has("rules:read") {
					row["rules_revision"] = visibleVersion(p, g, n.NodeSummary)
				}
				create, _ := eligible(v.server.flows.Read(), g, "create")
				row["can_create"] = n.Role == "manage" && n.SupportsTransactions && len(g.Paths) == 0 && create.Mode == integration.Direct
			}
			if g.Has("alerts:read") {
				row["alert"] = alertKind(n, g, p)
			}
			items = append(items, row)
		}
		if kind != "stream" {
			if page != nil {
				page["items"] = items
				v.send(200, page)
				return
			}
			v.send(200, map[string]any{"items": items})
			return
		}
		flush, ok := v.w.(http.Flusher)
		if !ok {
			v.fail(503, "stream_unavailable")
			return
		}
		if !started {
			v.audit.Code = 200
			v.w.Header().Set("Content-Type", "text/event-stream")
			v.w.Header().Set("X-Accel-Buffering", "no")
			v.w.WriteHeader(200)
			started = true
		}
		v.server.feed.watch(p, time.Now())
		recent := v.server.recentEvents(p, time.Now().Add(-time.Minute))
		data, _ := json.Marshal(map[string]any{"at": f.At, "items": items, "stream_id": v.server.feed.epoch, "events": recent[:min(len(recent), 50)]})
		if _, err := fmt.Fprintf(v.w, "event: snapshot\ndata: %s\n\n", data); err != nil {
			return
		}
		flush.Flush()
		select {
		case <-sig:
			return
		case <-ctx.Done():
			return
		case <-time.After(4 * time.Second):
		}
	}
}
