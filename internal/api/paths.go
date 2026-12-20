package api

import (
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

func pathsAuthorized(p integration.Principal, c workflow.Catalog, row workflow.Path, scope string) bool {
	if row.Tenant != p.Tenant || len(row.Hops) == 0 {
		return false
	}
	for i, h := range row.Hops {
		g, ok := p.Grant(h.Server)
		if !ok || !g.Has("paths:read") || !g.Has(scope) || !c.Enabled(g) {
			return false
		}
		if (len(g.Paths) > 0 || row.App != p.ID) && !slices.Contains(g.Paths, row.ID) {
			return false
		}
		owner := c.Owners[workflow.Key(h.Server, h.Rule)]
		own := owner.App == p.ID && owner.Tenant == p.Tenant && owner.Fingerprint == h.Fingerprint
		if !slices.Contains(g.Rules, h.Rule) && (g.OwnOnly && !own || len(g.Rules) > 0 && !(own && (g.Has("rules:create") || g.Has("rules:manage_own")))) {
			return false
		}
		r, next := savedEndpoint(row, i)
		if !workflow.VisibleEndpoint(g, r, next) {
			return false
		}
	}
	return true
}
func savedEndpoint(row workflow.Path, i int) (model.Rule, string) {
	h := row.Hops[i]
	next := ""
	if i+1 < len(row.Hops) {
		next = row.Hops[i+1].Server
	}
	return model.Rule{ID: h.Rule, ListenAddr: h.Listen, ListenPort: h.Port, RemoteHost: h.Host, RemotePort: h.Remote, TCP: row.TCP, UDP: row.UDP, Enabled: row.Enabled}, next
}

// These rights apply to existing bindings. Only the complete preview can
// decide on a replacement target, current device role or port availability.
func pathView(row workflow.Path, p integration.Principal, c workflow.Catalog) map[string]any {
	out := showPath(row, &p)
	allowed := p.ID == row.App
	canSubmit := allowed
	update, remove := workflow.Decision{Mode: integration.Direct}, workflow.Decision{Mode: integration.Direct}
	for i, h := range row.Hops {
		g, _ := p.Grant(h.Server)
		if !g.Has("paths:write") || !g.Has("targets:read") || g.Mode == integration.ReadOnly {
			allowed = false
		}
		canSubmit = canSubmit && g.Has("proposals:submit")
		r, next := savedEndpoint(row, i)
		reuse := c.Endpoint(g, "reuse", r, next)
		update = update.Combine(reuse)
		remove = remove.Combine(reuse)
		owner := c.Owners[workflow.Key(h.Server, h.Rule)]
		if owner.PathManaged && len(c.References(h.Server, h.Rule)) == 1 {
			if !g.CanAct("delete", true) {
				remove = workflow.Refuse("scope_denied")
			}
			remove = remove.Combine(c.Endpoint(g, "delete", r, next))
		}
	}
	if !allowed {
		update = workflow.Refuse("scope_denied")
		remove = update
	}
	permitted := update.Allowed() || remove.Allowed()
	rights := map[string]any{
		"can_read": true, "can_update": update.Mode == integration.Direct,
		"can_delete": remove.Mode == integration.Direct, "can_preview": permitted,
		"can_submit":        canSubmit && permitted,
		"requires_approval": update.Mode == integration.Request || remove.Mode == integration.Request,
	}
	if !permitted {
		rights["denied_reason"] = update.Reason
	}
	out["permissions"] = rights
	return out
}

func showPath(row workflow.Path, p *integration.Principal) map[string]any {
	out := map[string]any{"id": row.ID, "name": row.Name, "group": row.Group, "priority": row.Priority, "tcp": row.TCP, "udp": row.UDP, "enabled": row.Enabled, "status": map[bool]string{true: "enabled", false: "disabled"}[row.Enabled]}
	if row.Revision != "" {
		out["revision"] = row.Revision
	}
	if !row.Created.IsZero() {
		out["created_at"] = row.Created
	}
	if !row.Updated.IsZero() {
		out["updated_at"] = row.Updated
	}
	if p == nil || row.App == p.ID {
		out["app_id"], out["tenant"], out["external_id"] = row.App, row.Tenant, row.External
	}
	hops := []any{}
	for i, h := range row.Hops {
		g := integration.Grant{}
		if p != nil {
			g, _ = p.Grant(h.Server)
		}
		if i == 0 {
			out["entry_server_id"] = h.Server
			if p == nil || g.Has("business:read") {
				out["client_host"] = row.ClientHost
				out["client_port"] = row.ClientPort
				out["client_address_id"] = row.ClientAddress
			}
		}
		v := map[string]any{"server_id": h.Server}
		if p == nil || g.Has("rules:read") {
			if synthetic(h.Rule) {
				v["planned"] = true
			} else {
				v["rule_id"] = h.Rule
			}
			v["listen_port"] = h.Port
			if p == nil || g.Has("targets:read") {
				v["listen_addr"] = h.Listen
				v["remote_host"] = h.Host
				v["remote_port"] = h.Remote
				if h.Address != "" {
					v["address_id"] = h.Address
				}
			}
		}
		hops = append(hops, v)
	}
	out["hops"] = hops
	return out
}

func (s *Server) managedPaths(w http.ResponseWriter, r *http.Request) {
	if !operator(r).admin() {
		writeErr(w, 403, "需要管理员权限")
		return
	}
	if s.flows.Err() != nil || s.apps.Err() != nil {
		writeErr(w, 503, "存储不可用，无法安全核对线路")
		return
	}
	c := s.flows.Read()
	apps := s.apps.Read().Apps
	q := r.URL.Query()
	rows := []workflow.Path{}
	for _, p := range c.Paths {
		if server, rule := q.Get("server_id"), q.Get("rule_id"); server != "" || rule != "" {
			found := false
			for _, h := range p.Hops {
				if (server == "" || h.Server == server) && (rule == "" || h.Rule == rule) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if id := q.Get("app_id"); id != "" && p.App != id {
			continue
		}
		if filter := strings.ToLower(q.Get("search")); filter != "" && !strings.Contains(strings.ToLower(strings.Join([]string{p.Name, p.External, p.ClientHost, p.Group, p.ID}, " ")), filter) {
			continue
		}
		rows = append(rows, p)
	}
	sortPaths(rows)
	limit, _ := strconv.Atoi(q.Get("limit"))
	off, _ := strconv.Atoi(q.Get("offset"))
	if limit < 1 {
		limit = 25
	}
	page := pageOf(rows, pageRequest{Offset: max(0, off), Limit: min(100, limit)})
	items := []any{}
	for _, p := range page["items"].([]workflow.Path) {
		row := showPath(p, nil)
		if app, ok := apps[p.App]; ok {
			row["app_name"] = app.Name
		} else if p.App == "local-management" {
			row["app_name"] = "独立管理面板"
		} else {
			row["app_name"] = "已撤销应用"
			row["revoked"] = true
		}
		refs := []any{}
		for _, h := range p.Hops {
			ids := c.References(h.Server, h.Rule)
			// Show a small sample. Thousands of paths can reference one IX listener.
			visible := ids[:min(len(ids), 6)]
			names := []string{}
			for _, id := range visible {
				names = append(names, c.Paths[id].Name)
			}
			refs = append(refs, map[string]any{"server_id": h.Server, "rule_id": h.Rule, "paths": visible, "names": names, "count": len(ids), "managed": c.Owners[workflow.Key(h.Server, h.Rule)].PathManaged})
		}
		row["references"] = refs
		row["health"] = s.routeHealth.current(p, time.Now())
		items = append(items, row)
	}
	page["items"] = items
	page["revision"] = c.Epoch
	writeJSON(w, 200, page)
}
func sortPaths(rows []workflow.Path) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Group != b.Group {
			return a.Group < b.Group
		}
		if a.Priority != b.Priority {
			return a.Priority < b.Priority
		}
		if a.ClientHost != b.ClientHost {
			return a.ClientHost < b.ClientHost
		}
		if a.ClientPort != b.ClientPort {
			return a.ClientPort < b.ClientPort
		}
		return a.ID < b.ID
	})
}
func (v *externalRequest) paths(id string) {
	v.audit.Action = "paths.read"
	if !slices.Contains(v.app.Scopes, "paths:read") {
		v.fail(403, "scope_denied")
		return
	}
	c := v.server.flows.Read()
	if id != "" {
		path, ok := c.Paths[id]
		if !ok || !pathsAuthorized(v.app, c, path, "paths:read") {
			v.fail(404, "not_found")
			return
		}
		v.w.Header().Set("ETag", `"`+path.Revision+`"`)
		v.send(200, pathView(path, v.app, c))
		return
	}
	page, ok := v.page()
	if !ok {
		return
	}
	since, _ := time.Parse(time.RFC3339Nano, page.Since)
	if page.Since != "" && since.IsZero() {
		v.fail(400, "invalid_since")
		return
	}
	rows := []workflow.Path{}
	for _, path := range c.Paths {
		if path.Updated.After(since) && pathsAuthorized(v.app, c, path, "paths:read") {
			rows = append(rows, path)
		}
	}
	sortPaths(rows)
	out := pageOf(rows, page)
	items := []any{}
	for _, p := range out["items"].([]workflow.Path) {
		items = append(items, pathView(p, v.app, c))
	}
	out["items"] = items
	v.w.Header().Set("ETag", quoteHash(out))
	v.send(200, out)
}

func (s *Server) detachRevoked(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可解除已撤销应用的线路绑定")
		return
	}
	var input struct {
		App     string `json:"app_id"`
		Confirm bool   `json:"confirm"`
	}
	if appBody(r, &input, 1024) != 0 || !input.Confirm || !integration.ObjectID.MatchString(input.App) {
		writeErr(w, 400, "请核对并确认来源应用")
		return
	}
	if s.apps.Err() != nil || s.flows.Err() != nil {
		writeErr(w, 503, "存储不可用")
		return
	}
	if _, active := s.apps.Read().Apps[input.App]; active {
		writeErr(w, 409, "来源应用尚未撤销，需在来源应用中操作")
		return
	}
	id := r.PathValue("id")
	if err := s.flows.DetachRevoked(id, input.App, expected(r)); err != nil {
		writeErr(w, flowCode(err), err.Error())
		return
	}
	_ = s.apps.Record(integration.Audit{Subject: "owner", App: input.App, Action: "path.detach_revoked", Operation: id, Code: 200})
	writeJSON(w, 200, map[string]bool{"detached": true})
}
