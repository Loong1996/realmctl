package api

import (
	"net"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/ops"
	"realmctl/internal/sshlink"
	"realmctl/internal/workflow"
)

type checkPaths struct {
	IDs []string `json:"path_ids"`
}

func (v *externalRequest) healthRoute(parts []string) bool {
	if len(parts) == 1 && parts[0] == "test-points" {
		v.points()
		return true
	}
	if len(parts) < 2 || parts[0] != "paths" {
		return false
	}
	var id, action string
	switch {
	case len(parts) == 2 && (parts[1] == "health" || parts[1] == "check"):
		action = parts[1]
	case len(parts) == 3 && integration.ObjectID.MatchString(parts[1]) && (parts[2] == "health" || parts[2] == "check"):
		id, action = parts[1], parts[2]
	default:
		return false
	}
	v.audit.Action = "paths." + action
	s := v.server
	c := s.flows.Read()
	if action == "check" {
		if v.r.Method != "POST" {
			v.method("POST")
			return true
		}
		var batch checkPaths
		if id != "" {
			if v.r.ContentLength != 0 {
				if code := appBody(v.r, &struct{}{}, 512); code != 0 {
					v.fail(code, "invalid_body")
					return true
				}
			}
			batch.IDs = []string{id}
		} else if code := appBody(v.r, &batch, 8192); code != 0 {
			v.fail(code, "invalid_body")
			return true
		}
		if !slices.Contains(v.app.Scopes, "health:check") {
			v.fail(403, "scope_denied")
			return true
		}
		if len(batch.IDs) == 0 || len(batch.IDs) > 50 {
			v.fail(400, "invalid_batch")
			return true
		}
		for _, key := range batch.IDs {
			if !pathsAuthorized(v.app, c, c.Paths[key], "health:check") {
				v.fail(404, "not_found")
				return true
			}
		}
		release, ok := v.admitWrite(len(batch.IDs))
		if !ok {
			return true
		}
		defer release()
		if !v.valid() {
			v.fail(401, "invalid_token")
			return true
		}
		if !s.routeHealth.queue(batch.IDs, s.flows.Limits(), identity(v.app)) {
			v.fail(429, "check_queue_full")
			return true
		}
		v.send(202, map[string]any{"queued": true, "path_ids": batch.IDs})
		return true
	}
	if v.r.Method != "GET" {
		v.method("GET")
		return true
	}
	if !slices.Contains(v.app.Scopes, "health:read") {
		v.fail(403, "scope_denied")
		return true
	}
	now := time.Now().UTC()
	if id != "" {
		path := c.Paths[id]
		if !pathsAuthorized(v.app, c, path, "health:read") {
			v.fail(404, "not_found")
			return true
		}
		sample := s.routeHealth.current(path, now)
		v.w.Header().Set("ETag", quoteHash(sample))
		v.send(200, sample)
		return true
	}
	page, ok := v.page()
	if !ok {
		return true
	}
	since, e := time.Parse(time.RFC3339Nano, page.Since)
	if page.Since != "" && e != nil {
		v.fail(400, "invalid_since")
		return true
	}
	rows := []workflow.Sample{}
	for _, path := range c.Paths {
		if !pathsAuthorized(v.app, c, path, "health:read") {
			continue
		}
		sample := s.routeHealth.current(path, now)
		if page.Since == "" || sample.At.After(since) {
			rows = append(rows, sample)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	out := pageOf(rows, page)
	v.w.Header().Set("ETag", quoteHash(out))
	v.send(200, out)
	return true
}

func (s *Server) managedHealth(w http.ResponseWriter, r *http.Request) {
	if !operator(r).admin() {
		writeErr(w, 403, "仅管理员可检查线路")
		return
	}
	c := s.flows.Read()
	if r.Method == "GET" {
		p := c.Paths[r.URL.Query().Get("id")]
		if p.ID == "" {
			writeErr(w, 404, "线路不存在")
			return
		}
		writeJSON(w, 200, map[string]any{"current": s.routeHealth.current(p, time.Now()), "history": s.routeHealth.history(p.ID)})
		return
	}
	var q checkPaths
	if appBody(r, &q, 8192) != 0 || len(q.IDs) == 0 || len(q.IDs) > 100 {
		writeErr(w, 400, "请选择 1 至 100 条线路")
		return
	}
	for _, id := range q.IDs {
		if c.Paths[id].ID == "" {
			writeErr(w, 404, "线路已移除")
			return
		}
	}
	if !s.routeHealth.queue(q.IDs, s.flows.Limits(), identity(s.panelPrincipal(operator(r).Operator))) {
		w.Header().Set("Retry-After", "10")
		writeErr(w, 429, "检测队列已满")
		return
	}
	writeJSON(w, 202, map[string]any{"queued": true, "path_ids": q.IDs})
}

func validPoint(pt workflow.Point, p workflow.Path, hidden map[string]bool) bool {
	if p.ID == "" || pt.Path != p.ID || pt.Name == "" || !workflow.ValidText(pt.Name, 80) || !workflow.ValidText(pt.Region, 64) || !workflow.ValidText(pt.ISP, 64) || pt.Public && !pt.AllowApps ||
		!integration.ValidDestination(pt.URL) || pt.MaxBytes < 1 || pt.MaxBytes > 1<<20 {
		return false
	}
	u, e := url.Parse(pt.URL)
	if e != nil {
		return false
	}
	host, e := ops.BusinessHost(u.Hostname())
	if e != nil {
		return false
	}
	if net.ParseIP(host) == nil {
		last := host[strings.LastIndex(host, ".")+1:]
		if last == "" || last[0] >= '0' && last[0] <= '9' {
			return false
		}
		for _, suffix := range []string{".lan", ".local", ".internal", ".home.arpa", ".onion", ".localdomain"} {
			if strings.HasSuffix(host, suffix) {
				return false
			}
		}
	}
	port := 443
	if u.Port() != "" {
		port, e = strconv.Atoi(u.Port())
		if e != nil || port < 1 || port > 65535 {
			return false
		}
	}
	if pt.Probe && (!p.TCP || p.ClientHost != host || p.ClientPort != port) {
		return false
	}
	return hidden != nil && !hidden[host]
}

// A landing host can remain active after its profile changes. Include
// every saved hop, not just the addresses for this particular test point.
func privateDestinations(c workflow.Catalog) map[string]bool {
	hidden := map[string]bool{}
	for _, profile := range c.Profiles {
		for _, a := range profile.Addresses {
			if a.Kind == "private" {
				hidden[a.Host] = true
			}
		}
		for _, t := range profile.Targets {
			hidden[t.Host] = true
		}
	}
	for _, path := range c.Paths {
		for _, h := range path.Hops {
			hidden[h.Host] = true
		}
	}
	return hidden
}

// Construct one exclusion set per list read. Snapshot clones the entire
// server state, so constructing it once per point is prohibitively expensive.
func (s *Server) pointExclusions(c workflow.Catalog) map[string]bool {
	hosts, err := sshlink.Inventory(s.Engine.DataDir)
	if err != nil {
		return nil
	}
	hidden := privateDestinations(c)
	exclude := func(addr string) {
		if _, v, ok := strings.Cut(addr, "@"); ok {
			addr = v
		}
		if host, _, e := net.SplitHostPort(addr); e == nil {
			addr = host
		}
		host := strings.ToLower(strings.Trim(addr, "[]."))
		if ip := net.ParseIP(host); ip != nil {
			host = ip.String()
		}
		hidden[host] = true
	}
	for _, addr := range hosts {
		exclude(addr)
	}
	if api, err := url.Parse(s.portal.origin); err == nil {
		exclude(api.Hostname())
	}
	state := s.Engine.Store.Snapshot()
	exclude(state.Settings.APIListen)
	exclude(state.Settings.PeerListen)
	for _, linked := range state.Servers {
		exclude(linked.Address)
		exclude(linked.SSH)
	}
	for _, rule := range state.Rules {
		exclude(rule.RemoteHost)
	}
	return hidden
}

func (s *Server) publicPoint(pt workflow.Point, c workflow.Catalog) bool {
	return validPoint(pt, c.Paths[pt.Path], s.pointExclusions(c))
}

func (s *Server) managePoint(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可授权测试点")
		return
	}
	c := s.flows.Read()
	if r.Method == "GET" {
		points := []workflow.Point{}
		for _, v := range c.Points {
			points = append(points, v)
		}
		sort.Slice(points, func(i, j int) bool { return points[i].ID < points[j].ID })
		writeJSON(w, 200, map[string]any{"items": points, "revision": workflow.Hash(c.Points)})
		return
	}
	var pt workflow.Point
	if r.Method == "POST" {
		if code := appBody(r, &pt, 8192); code != 0 {
			writeErr(w, code, "测试点格式错误")
			return
		}
		if pt.MaxBytes == 0 {
			pt.MaxBytes = 65536
		}
		if !s.publicPoint(pt, c) {
			writeErr(w, 400, "请核对 HTTPS 测试地址、关联线路和公开范围")
			return
		}
	}
	err := s.flows.Update(func(current *workflow.Catalog) error {
		if expected(r) != workflow.Hash(current.Points) {
			return workflow.ErrConflict
		}
		if r.Method == "DELETE" {
			if _, ok := current.Points[r.PathValue("id")]; !ok {
				return workflow.ErrMissing
			}
			delete(current.Points, r.PathValue("id"))
		} else {
			if pt.ID == "" {
				pt.ID = integration.Random(16)
			} else if current.Points[pt.ID].ID == "" {
				return workflow.ErrMissing
			}
			if !validPoint(pt, current.Paths[pt.Path], privateDestinations(*current)) {
				return workflow.ErrConflict
			}
			for id, v := range current.Points {
				if v.Path == pt.Path && pt.Probe && v.Probe && id != pt.ID {
					return workflow.ErrConflict
				}
			}
			current.Points[pt.ID] = pt
		}
		return nil
	})
	if err != nil {
		writeErr(w, flowCode(err), err.Error())
		return
	}
	_ = s.apps.Record(integration.Audit{Subject: "owner", Code: 200, Action: "test_points." + r.Method})
	writeJSON(w, 200, map[string]any{"ok": true, "id": pt.ID})
}
func (v *externalRequest) points() {
	v.audit.Action = "test_points"
	if v.r.Method != "GET" {
		v.method("GET")
		return
	}
	if !slices.Contains(v.app.Scopes, "test-points:read") {
		v.fail(403, "scope_denied")
		return
	}
	page, ok := v.page()
	if !ok {
		return
	}
	c := v.server.flows.Read()
	type point struct {
		workflow.Point
		Status string `json:"path_status"`
	}
	rows := []point{}
	var hidden map[string]bool
	for _, pt := range c.Points {
		if !pt.AllowApps || !pathsAuthorized(v.app, c, c.Paths[pt.Path], "test-points:read") {
			continue
		}
		if hidden == nil {
			hidden = v.server.pointExclusions(c)
			if hidden == nil {
				v.fail(503, "point_unavailable")
				return
			}
		}
		if !validPoint(pt, c.Paths[pt.Path], hidden) {
			continue
		}
		status := "unknown"
		if pathsAuthorized(v.app, c, c.Paths[pt.Path], "health:read") {
			status = v.server.routeHealth.current(c.Paths[pt.Path], time.Now()).State
		}
		rows = append(rows, point{pt, status})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	v.send(200, pageOf(rows, page))
}
