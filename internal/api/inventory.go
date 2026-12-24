package api

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

func (s *Server) mountWorkflows(m *http.ServeMux) {
	m.HandleFunc("GET /api/work/receipts", s.auth(s.directReceipts))
	m.HandleFunc("POST /api/work/receipts/{id}", s.auth(s.directRecovery))
	m.HandleFunc("POST /api/work/requests/{id}/recover", s.auth(s.recoverWork))
	m.HandleFunc("GET /api/work/health", s.auth(s.managedHealth))
	m.HandleFunc("POST /api/work/health", s.auth(s.managedHealth))
	m.HandleFunc("GET /api/work/test-points", s.auth(s.managePoint))
	m.HandleFunc("POST /api/work/test-points", s.auth(s.managePoint))
	m.HandleFunc("DELETE /api/work/test-points/{id}", s.auth(s.managePoint))
	m.HandleFunc("GET /api/work/requests", s.auth(s.workList))
	m.HandleFunc("GET /api/work/requests/{id}", s.auth(s.workDetail))
	m.HandleFunc("POST /api/work/review", s.auth(s.workReview))
	m.HandleFunc("GET /api/work/resources", s.auth(s.resources))
	m.HandleFunc("PUT /api/work/limits", s.auth(s.resources))
	m.HandleFunc("POST /api/work/cleanup", s.auth(s.resources))
	m.HandleFunc("GET /api/work/export", s.auth(s.resources))
	m.HandleFunc("POST /api/work/paths/{id}/detach", s.auth(s.detachRevoked))
	m.HandleFunc("GET /api/work/paths", s.auth(s.managedPaths))
	m.HandleFunc("POST /api/work/preview", s.auth(s.managedSubmit))
	m.HandleFunc("POST /api/work/execute", s.auth(s.managedSubmit))
	m.HandleFunc("GET /api/work/profiles", s.auth(s.profileAPI))
	m.HandleFunc("GET /api/work/profiles/{id}/ports", s.auth(s.managedPorts))
	m.HandleFunc("POST /api/work/profiles/{id}/ports", s.auth(s.managedPorts))
	m.HandleFunc("PUT /api/work/profiles/{id}", s.auth(s.profileAPI))
	m.HandleFunc("PUT /api/work/profiles/{id}/checks", s.auth(s.profileAPI))
}
func (s *Server) serverNames() map[string]string {
	st := s.Engine.Store.Snapshot()
	names := map[string]string{"local": "本机"}
	if st.LocalName != "" {
		names["local"] = st.LocalName
	}
	for _, v := range st.Servers {
		names[v.ID] = v.Name
	}
	return names
}

// Server group grants expand at issuance. Adding a machine to the group
// never silently expands an existing grant. Removing it revokes access.
func (s *Server) expandGroups(in *integration.Registration) error {
	c := s.flows.Read()
	var out []integration.Grant
	for _, g := range in.Grants {
		if g.Group == "" {
			out = append(out, g)
			continue
		}
		var ids []string
		for id, p := range c.Profiles {
			if p.Group == g.Group && (g.Server == "" || id == g.Server) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return errors.New("业务分组不存在或服务器不属于该组")
		}
		sort.Strings(ids)
		for _, id := range ids {
			row := g
			row.Server = id
			out = append(out, row)
		}
		if len(out) > 128 {
			return errors.New("业务分组展开后超过 128 台")
		}
	}
	in.Grants = out
	return nil
}

// The panel shows both legacy per-direction settings and the simple
// unregistered toggle. This projection never grants applications access.
func panelProfile(c workflow.Catalog, id string) (workflow.Profile, bool) {
	p, registered := c.Profiles[id]
	if !registered && c.PanelChecks[id] {
		p.ProbeEntry = true
		p.ProbeTargets = true
	}
	return p, registered
}

func (s *Server) profileAPI(w http.ResponseWriter, r *http.Request) {
	if who := operator(r); who.ID != "owner" && !(r.Method == "GET" && who.admin()) {
		writeErr(w, 403, "仅本机所有者可维护业务地址和端口池")
		return
	}
	if s.flows.Err() != nil {
		writeErr(w, 503, "线路存储暂不可用")
		return
	}
	names := s.serverNames()
	if r.Method == "GET" {
		ids := []string{"local"}
		for id := range names {
			if id != "local" {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids[1:], func(i, j int) bool {
			a, b := ids[i+1], ids[j+1]
			if names[a] == names[b] {
				return a < b
			}
			return names[a] < names[b]
		})
		c := s.flows.Read()
		rows := []any{}
		for _, id := range ids {
			p, ok := panelProfile(c, id)
			rows = append(rows, map[string]any{"server_id": id, "name": names[id], "registered": ok, "profile": p, "revision": workflow.Hash(p)})
		}
		writeJSON(w, 200, map[string]any{"items": rows, "server_defaults": true})
		return
	}
	id := r.PathValue("id")
	known := map[string]bool{}
	for k := range names {
		known[k] = true
	}
	if !known[id] {
		writeErr(w, 404, "服务器不存在")
		return
	}
	var p workflow.Profile
	checksOnly := strings.HasSuffix(r.URL.Path, "/checks")
	if checksOnly {
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		if code := appBody(r, &input, 1024); code != 0 || input.Enabled == nil {
			writeErr(w, 400, "请指定是否启用线路健康检测")
			return
		}
		p.ProbeEntry, p.ProbeTargets = *input.Enabled, *input.Enabled
	} else if code := appBody(r, &p, 128<<10); code != 0 {
		writeErr(w, code, "业务配置格式不正确")
		return
	}
	if err := p.Validate(id, known); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if expected(r) == "" {
		writeErr(w, 428, "请先读取业务配置版本")
		return
	}
	release, ok := s.flowWrite.acquire(r.Context(), id)
	if !ok {
		writeErr(w, 503, "暂时无法更新业务资料")
		return
	}
	defer release()
	err := s.flows.Update(func(c *workflow.Catalog) error {
		before, registered := panelProfile(*c, id)
		if expected(r) != workflow.Hash(before) {
			return workflow.ErrConflict
		}
		delete(c.PanelChecks, id)
		if checksOnly {
			if !registered {
				if p.ProbeEntry {
					if c.PanelChecks == nil {
						c.PanelChecks = map[string]bool{}
					}
					c.PanelChecks[id] = true
				}
				return nil
			}
			before.ProbeEntry, before.ProbeTargets = p.ProbeEntry, p.ProbeTargets
			p = before
		}
		c.Profiles[id] = p
		return nil
	})
	if errors.Is(err, workflow.ErrConflict) {
		writeErr(w, 412, "资料已变化，请重新读取")
		return
	}
	if err != nil {
		writeErr(w, 507, "无法保存业务资料，请检查磁盘和数据目录")
		return
	}
	_ = s.apps.Record(integration.Audit{Subject: "owner", Action: "profile.update", Server: id, Code: 200})
	writeJSON(w, 200, map[string]any{"ok": true, "revision": workflow.Hash(p)})
}

func scoped(c workflow.Catalog, p integration.Principal, g integration.Grant, n NodeSummary) integration.Grant {
	g.Visible = map[string]bool{}
	g.Owned = map[string]bool{}
	for _, r := range n.Rules {
		if c.Own(p.Application, g.Server, r) {
			g.Owned[r.ID] = true
		}
		g.Visible[r.ID] = c.Visible(p.Application, g, r) && bound(p.Entry, g, r)
	}
	return g
}

// Availability on a server is an upper bound. A complete endpoint and a
// fresh device version are required to decide an individual write.
func eligible(c workflow.Catalog, g integration.Grant, action string) (workflow.Decision, bool) {
	if g.Mode == integration.ReadOnly || !g.Has("rules:read") || !g.CanAct(action, true) {
		return workflow.Refuse("scope_denied"), false
	}
	if action == "create" && g.MaxRules > 0 && len(g.Owned) >= g.MaxRules {
		return workflow.Refuse("rule_limit"), false
	}
	_, registered := c.Profiles[g.Server]
	direct, request := len(g.Policies) == 0, false
	if !registered && direct && !workflow.LegacyEndpoints(g) {
		return workflow.Refuse("profile_required"), false
	}
	for _, row := range g.Policies {
		if len(row.Actions) > 0 && !slices.Contains(row.Actions, action) {
			continue
		}
		if !registered && (len(row.Targets) == 0 || len(row.Next) != 0) {
			continue
		}
		switch row.Mode {
		case integration.Direct:
			direct = true
		case integration.Request:
			request = true
		}
	}
	if g.Mode == integration.Request {
		direct, request = false, direct || request
	}
	if direct {
		return workflow.Decision{Mode: integration.Direct}, request && g.Has("proposals:submit")
	}
	if request {
		if !g.Has("proposals:submit") {
			return workflow.Refuse("scope_denied"), false
		}
		return workflow.Decision{Mode: integration.Request}, false
	}
	return workflow.Refuse("policy_denied"), false
}

func ability(c workflow.Catalog, p integration.Principal, g integration.Grant, n NodeSummary, r *model.Rule) map[string]any {
	actions := make(map[string]string, 4)
	result := map[string]any{"can_read": true, "actions": actions}
	ask, permitted := false, false
	reason := ""
	for _, name := range []string{"create", "update", "delete", "toggle"} {
		d, mixed := eligible(c, g, name)
		if n.Role != "manage" || !n.SupportsTransactions {
			d = workflow.Refuse("node_read_only")
		} else if !c.Enabled(g) || len(g.Paths) > 0 {
			d = workflow.Refuse("resource_denied")
		} else if r != nil && name != "create" {
			mixed = false
			d = c.Decide(p.Application, g, name, *r, c.Next(g, *r))
			if len(c.References(g.Server, r.ID)) > 0 {
				d = workflow.Refuse("path_in_use")
			}
		}
		actions[name] = d.Mode
		if d.Allowed() && mixed {
			actions[name] = "mixed"
			ask = true
		}
		result["can_"+name] = d.Mode == integration.Direct
		permitted = permitted || d.Allowed()
		ask = ask || d.Mode == integration.Request
		if d.Reason != "" && reason == "" {
			reason = d.Reason
		}
	}
	result["requires_approval"] = ask
	result["can_preview"] = permitted
	result["can_submit"] = permitted && g.Has("proposals:submit")
	if !permitted {
		result["denied_reason"] = reason
	}
	return result
}
func quoteHash(v any) string { return `"` + workflow.Hash(v) + `"` }
func visibleProfile(p integration.Principal, g integration.Grant, c workflow.Catalog) workflow.Profile {
	profile := c.Profiles[g.Server]
	profile.Addresses = nil
	profile.Next = nil
	profile.Targets = nil
	if !g.Has("ports:read") {
		profile.Ports = nil
		profile.Reserved = nil
		profile.Excluded = nil
	}
	if !g.Has("targets:read") {
		profile.Listen = nil
	}
	for _, a := range c.Profiles[g.Server].Addresses {
		if a.Kind != "private" || g.Has("targets:read") {
			profile.Addresses = append(profile.Addresses, a)
		}
	}
	if g.Has("targets:read") {
		for _, id := range c.Profiles[g.Server].Next {
			if ng, ok := p.Grant(id); ok && c.Enabled(ng) && ng.Has("business:read") {
				profile.Next = append(profile.Next, id)
			}
		}
	}
	return profile
}
func (v *externalRequest) device(g integration.Grant, kind string) {
	if kind == "ports" && v.r.Method == "POST" {
		if !v.server.flows.Read().Enabled(g) {
			v.fail(404, "not_found")
			return
		}
		v.portPlan(g)
		return
	}
	if v.r.Method != "GET" {
		v.method("GET")
		return
	}
	c := v.server.flows.Read()
	if !c.Enabled(g) {
		v.fail(404, "not_found")
		return
	}
	if kind == "ports" && !g.Has("ports:read") {
		v.fail(403, "scope_denied")
		return
	}
	n, _, ok := v.node(g)
	if !ok {
		return
	}
	g = scoped(c, v.app, g, n)
	v.audit.Action = "servers." + kind
	w := ability(c, v.app, g, n, nil)
	switch kind {
	case "permissions":
		w["server_id"] = g.Server
		w["scopes"] = g.Scopes
		mode := g.Mode
		if mode == "" {
			mode = integration.ReadOnly
			if g.CanChange() {
				mode = integration.Direct
			}
		}
		w["mode"] = mode
		w["own_only"] = g.OwnOnly
		w["max_rules"], w["max_paths"] = g.MaxRules, g.MaxPaths
		v.send(200, w)
	case "ports":
		ports := []int{}
		for _, row := range n.Rules {
			if g.Sees(row.ID) {
				ports = append(ports, row.ListenPort)
			}
		}
		sort.Ints(ports)
		profile := c.Profiles[g.Server]
		v.w.Header().Set("ETag", v.validator(g, n, ""))
		v.send(200, map[string]any{"server_id": g.Server, "used": ports, "pools": append([]integration.Range{}, profile.Ports...), "reserved": append([]integration.Range{}, profile.Reserved...), "excluded": append([]integration.Range{}, profile.Excluded...)})
	default:
		out := map[string]any{"id": g.Server, "name": v.server.serverNames()[g.Server], "online": true, "realm_running": n.RealmRunning, "permissions": w}
		if g.Has("business:read") {
			out["business"] = visibleProfile(v.app, g, c)
		}
		v.w.Header().Set("ETag", quoteHash(out))
		v.send(200, out)
	}
}

type pageRequest struct {
	Offset, Limit int
	Since         string
}

func pagination(q url.Values) (pageRequest, bool) {
	p := pageRequest{Limit: 25}
	for k, values := range q {
		if len(values) != 1 {
			return p, false
		}
		if k == "since" {
			p.Since = values[0]
			if len(p.Since) > 64 {
				return p, false
			}
			continue
		}
		n, err := strconv.Atoi(values[0])
		if err != nil || n < 0 || n > 1e7 {
			return p, false
		}
		switch k {
		case "offset":
			p.Offset = n
		case "limit":
			if n < 1 || n > 100 {
				return p, false
			}
			p.Limit = n
		default:
			return p, false
		}
	}
	return p, true
}
func pageOf[T any](items []T, p pageRequest) map[string]any {
	start := min(p.Offset, len(items))
	end := min(start+p.Limit, len(items))
	rows := items[start:end]
	if rows == nil {
		rows = []T{}
	}
	return map[string]any{"items": rows, "total": len(items), "offset": p.Offset, "limit": p.Limit, "has_more": end < len(items)}
}
func (v *externalRequest) page() (pageRequest, bool) {
	q, e := url.ParseQuery(v.r.URL.RawQuery)
	p, ok := pagination(q)
	if q.Has("since") && !slices.Contains([]string{v1Root + "/paths", v1Root + "/proposals", v1Root + "/events", v1Root + "/paths/health"}, v.r.URL.Path) {
		ok = false
	}
	if e != nil || !ok {
		v.fail(400, "unsupported_request")
		return p, false
	}
	return p, true
}
func pagedRead(r *http.Request) bool {
	if r.Method != "GET" {
		return false
	}
	s := strings.TrimPrefix(r.URL.Path, v1Root+"/")
	return s == "paths" || s == "paths/health" || s == "proposals" || s == "test-points" || s == "events" || s == "servers" || strings.HasPrefix(s, "servers/") && strings.HasSuffix(s, "/rules")
}

// The local management panel shares the port checker with API clients. Its
// grants are generated here, never accepted over the wire.
func (s *Server) managedPorts(w http.ResponseWriter, r *http.Request) {
	who := operator(r)
	if !who.admin() {
		writeErr(w, 403, "仅管理员可查看端口池")
		return
	}
	p := s.panelPrincipal(who.Operator)
	g, ok := p.Grant(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "找不到服务器")
		return
	}
	v := externalRequest{server: s, app: p, r: r, w: w, audit: integration.Audit{Request: integration.Random(12), Subject: who.ID}, valid: func() bool {
		return p.Generation != "" && subjectVersion(s.Engine.Store.Snapshot(), who.ID) == p.Generation
	}}
	v.device(g, "ports")
}
