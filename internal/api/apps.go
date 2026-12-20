package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
)

var jsonKey = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Reject duplicate or differently cased keys and null values. In particular
// an explicit empty rule list must never decode as an unrestricted grant.
func inspectJSON(dec *json.Decoder, depth int) error {
	if depth > 12 {
		return ops.ErrInvalidEdit
	}
	t, err := dec.Token()
	if err != nil || t == nil {
		return ops.ErrInvalidEdit
	}
	if delim, ok := t.(json.Delim); ok {
		if delim != '{' && delim != '[' {
			return ops.ErrInvalidEdit
		}
		keys := map[string]bool{}
		for dec.More() {
			if delim == '{' {
				k, err := dec.Token()
				name, ok := k.(string)
				if err != nil || !ok || !jsonKey.MatchString(name) || keys[name] {
					return ops.ErrInvalidEdit
				}
				keys[name] = true
			}
			if err = inspectJSON(dec, depth+1); err != nil {
				return err
			}
		}
		_, err = dec.Token()
	}
	return err
}
func strictJSON(raw []byte, dest any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if inspectJSON(dec, 0) != nil {
		return ops.ErrInvalidEdit
	}
	if _, e := dec.Token(); e != io.EOF {
		return ops.ErrInvalidEdit
	}
	dec = json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dest)
}
func appBody(r *http.Request, dest any, limit int64) int {
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" || len(r.Header.Values("Content-Type")) != 1 || r.Header.Get("Content-Encoding") != "" {
		return 415
	}
	defer r.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if int64(len(raw)) > limit {
		return 413
	}
	if err != nil || strictJSON(raw, dest) != nil {
		return 400
	}
	return 0
}
func (s *Server) mountApps(mux *http.ServeMux) {
	for _, path := range []string{
		"GET /api/apps", "POST /api/apps", "PUT /api/apps/{id}", "DELETE /api/apps/{id}",
		"POST /api/apps/{id}/rotate", "POST /api/apps/{id}/pause", "POST /api/apps/{id}/resume",
		"GET /api/apps/audit", "PUT /api/apps/{id}/webhook", "DELETE /api/apps/{id}/webhook",
		"POST /api/apps/{id}/test", "POST /api/apps/{id}/disconnect", "POST /api/apps/{id}/retry",
	} {
		mux.HandleFunc(path, s.auth(s.manageApps))
	}
}
func (s *Server) loadNode(ctx context.Context, id string) (NodeSummary, model.LinkedServer, int) {
	if id == "local" {
		return s.summary("manage"), model.LinkedServer{}, 200
	}
	var node NodeSummary
	for _, p := range s.Engine.Store.Snapshot().Servers {
		if p.ID != id {
			continue
		}
		readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		status, raw, err := s.Peers.Read(readCtx, p, "/api/snapshot")
		if err != nil {
			return node, p, 503
		}
		if status == 403 || status == 401 {
			return node, p, 403
		}
		if status != 200 || json.Unmarshal(raw, &node) != nil || !configTag.MatchString(node.Revision) || (node.Role != "read" && node.Role != "manage") {
			return node, p, 502
		}
		return node, p, 200
	}
	return node, model.LinkedServer{}, 404
}
func binding(r model.Rule, editable bool) string {
	if editable {
		return integration.Digest(r.ID + "\x00" + r.Created)
	}
	// Explicitly limited toggle grants do not follow a different destination,
	// policy, port or restored record that reused the same rule ID.
	r.Enabled = false
	return ops.RuleRevision(r)
}
func bound(a integration.Entry, g integration.Grant, r model.Rule) bool {
	if g.Owned[r.ID] {
		return true
	}
	expected := a.Bindings[g.Server+"/"+r.ID]
	if expected == "" {
		return len(g.Rules) == 0 && !slices.Contains(g.Write, r.ID)
	}
	// Binding is decided at registration, regardless of OAuth downscoping.
	for _, original := range a.Grants {
		if original.Server == g.Server {
			return expected == binding(r, original.Editable(r.ID))
		}
	}
	return false
}
func (s *Server) pinRules(ctx context.Context, entry *integration.Entry) error {
	entry.Bindings = map[string]string{}
	for _, g := range entry.Grants {
		if len(g.Rules)+len(g.Write) == 0 {
			continue
		}
		node, _, status := s.loadNode(ctx, g.Server)
		if status != 200 {
			return errors.New("无法核对规则，请检查节点和配对权限")
		}
		available := map[string]model.Rule{}
		for _, r := range node.Rules {
			available[r.ID] = r
		}
		for _, ids := range [][]string{g.Rules, g.Write} {
			for _, id := range ids {
				r, ok := available[id]
				if !ok {
					return errors.New("授权的规则不存在")
				}
				entry.Bindings[g.Server+"/"+id] = binding(r, g.Editable(id))
			}
		}
	}
	return nil
}

type applicationView struct {
	integration.Application
	Pending     int             `json:"webhook_pending"`
	Failed      int             `json:"webhook_failed"`
	Connections int             `json:"oauth_sessions"`
	Connector   *connectorState `json:"connector,omitempty"`
}

var hookTypes = append([]string{"server.online", "server.offline", "server.status", "rules.changed", "alert.raised", "alert.resolved"}, workEvents...)

func (s *Server) manageApps(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可以管理第三方接入")
		return
	}
	if s.apps.Err() != nil {
		writeErr(w, 503, integration.ErrUnavailable.Error())
		return
	}
	now := time.Now().UTC()
	state := s.apps.Read()
	if r.Method == "GET" {
		if r.URL.Path == "/api/apps/audit" {
			logs, err := s.apps.Audit(r.URL.Query().Get("app_id"), 100)
			if err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"items": logs})
			return
		}
		items := []applicationView{}
		for _, a := range state.Apps {
			view := applicationView{Application: a.Application}
			for _, d := range state.Deliveries {
				if d.Event.AppID != a.ID {
					continue
				}
				if d.Failed {
					view.Failed++
				} else {
					view.Pending++
				}
			}
			for _, t := range state.Tokens {
				if t.AppID == a.ID && t.RefreshExpires.After(now) {
					view.Connections++
				}
			}
			if a.Kind == "connector" {
				view.Connector = s.portal.connectorInfo(a.ID)
			}
			items = append(items, view)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].Created.After(items[j].Created) })
		writeJSON(w, 200, map[string]any{"items": items, "origin": s.portal.origin, "scopes": integration.AllScopes, "webhook_events": hookTypes})
		return
	}
	id := r.PathValue("id")
	existing, ok := state.Apps[id]
	if id != "" && !ok {
		writeErr(w, 404, "应用不存在")
		return
	}
	action := "create"
	if id != "" {
		action = "update"
		if r.Method == "DELETE" {
			action = "revoke"
		}
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/webhook"):
		action = "webhook"
	case strings.HasSuffix(r.URL.Path, "/pause"):
		action = "pause"
	case strings.HasSuffix(r.URL.Path, "/resume"):
		action = "resume"
	case strings.HasSuffix(r.URL.Path, "/rotate"):
		action = "rotate"
	case strings.HasSuffix(r.URL.Path, "/test"):
		action = "test"
	case strings.HasSuffix(r.URL.Path, "/retry"):
		action = "retry"
	case strings.HasSuffix(r.URL.Path, "/disconnect"):
		action = "disconnect"
	}
	var a integration.Entry
	var key, hookKey string
	a = existing
	if action == "create" || action == "update" {
		var input integration.Registration
		if code := appBody(r, &input, 256<<10); code != 0 {
			writeErr(w, code, "应用配置格式无效")
			return
		}
		if err := s.expandGroups(&input); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if err := input.Validate(s.Engine.Store.Snapshot(), now); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if action == "create" {
			id = integration.Random(16)
			a.ID = id
			a.Created = now
		} else if input.Kind != a.Kind || input.Subject != a.Subject || input.Tenant != a.Tenant || input.Redirect != a.Redirect || input.Relay != a.Relay {
			writeErr(w, 400, "请新建应用来变更类型、租户、用户或接收地址")
			return
		}
		a.Registration = input
		a.Generation = integration.Random(16)
		if err := s.pinRules(r.Context(), &a); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if action == "create" {
			key = a.Rotate()
		}
	}
	if action == "pause" || action == "resume" {
		a.Paused = action == "pause"
		a.Generation = integration.Random(16)
	}
	if action == "rotate" {
		key = a.Rotate()
	}
	if action == "webhook" {
		if a.Kind != "service" {
			writeErr(w, 400, "Webhook 仅供独立服务应用使用")
			return
		}
		a.Hook, a.HookSecret, a.HookKeyID = "", "", ""
		a.HookEvents = nil
		if r.Method == "PUT" {
			var in struct {
				URL    string   `json:"url"`
				Events []string `json:"events"`
			}
			if appBody(r, &in, 4096) != 0 || !integration.ValidDestination(in.URL) || len(in.Events) == 0 || len(in.Events) > len(hookTypes) {
				writeErr(w, 400, "请指定可公开访问的 HTTPS 地址和订阅事件")
				return
			}
			scopes := a.Scopes()
			if !slices.Contains(scopes, "events:read") {
				writeErr(w, 400, "需要 events:read 权限")
				return
			}
			for i, v := range in.Events {
				if !slices.Contains(hookTypes, v) || !slices.Contains(scopes, eventScope(v)) || slices.Contains(in.Events[:i], v) {
					writeErr(w, 400, "事件无效、重复或未获授权")
					return
				}
			}
			a.Hook, a.HookEvents = in.URL, in.Events
			hookKey = integration.Secret("rcw_")
			a.HookSecret, a.HookKeyID = hookKey, integration.Random(12)
		}
	}
	err := s.apps.Update(func(st *integration.State) error {
		current, found := st.Apps[id]
		if action == "create" {
			if found || len(st.Apps) >= 128 {
				return integration.ErrLimit
			}
		} else if !found || current.Generation != existing.Generation || current.HookKeyID != existing.HookKeyID {
			return errors.New("授权已更新，请刷新后再操作")
		}
		switch action {
		case "test", "retry":
			if a.Hook == "" || !a.Expires.After(now) {
				return integration.ErrGrant
			}
			if action == "retry" {
				for i, d := range st.Deliveries {
					if d.Event.AppID == id && d.Failed {
						d.Next = now
						d.Failed = false
						d.Attempt = 0
						st.Deliveries[i] = d
					}
				}
			} else {
				if !roomForDelivery(st, id) {
					return integration.ErrLimit
				}
				st.Deliveries = append(st.Deliveries, integration.Delivery{Event: integration.Event{ID: integration.Random(16), Type: "test", Time: now, AppID: id}, Next: now, Generation: a.HookKeyID})
			}
			return nil
		case "disconnect":
			if a.Kind != "oauth" {
				return integration.ErrGrant
			}
			st.ClearAuthorization(id)
			return nil
		case "revoke":
			delete(st.Apps, id)
			st.ClearAuthorization(id)
			st.ClearEvents(id)
			for k, op := range st.Operations {
				if op.AppID == id && op.Status != "outcome_unknown" && op.Status != "pending" {
					delete(st.Operations, k)
				}
			}
			return nil
		case "update", "rotate", "pause", "resume":
			st.ClearAuthorization(id)
			st.ClearEvents(id)
		case "webhook":
			st.ClearEvents(id)
		}
		st.Apps[id] = a
		return nil
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if action != "retry" && action != "test" {
		s.portal.invalidate(id)
	}
	_ = s.apps.Record(integration.Audit{App: id, Subject: "owner", Action: "app." + action, Code: 200, Key: a.KeyID})
	result := map[string]any{"id": id, "ok": true}
	if action != "revoke" {
		result["app"] = a.Application
	}
	if key != "" {
		result["key"] = key
	}
	if hookKey != "" {
		result["webhook_secret"] = hookKey
	}
	writeJSON(w, 200, result)
}

func appActor(p integration.Principal) string {
	name := []rune(p.Name)
	if len(name) > 26 {
		name = name[:26]
	}
	return "App " + string(name) + " [" + p.ID[:10] + "]"
}
func appContext(ctx context.Context, p integration.Principal) context.Context {
	return peers.WithOperator(ctx, appActor(p))
}
