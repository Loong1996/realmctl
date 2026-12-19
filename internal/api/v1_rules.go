package api

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
)

var requestKey = regexp.MustCompile(`^[A-Za-z0-9._-]{16,100}$`)
var strongTag = regexp.MustCompile(`^"[0-9a-f]{64}"$`)

func (v *externalRequest) validator(g integration.Grant, n NodeSummary, id string) string {
	// Bind a validator to the representation, principal, resource and target
	// transaction. The peer still checks the actual config version under lock.
	data, _ := json.Marshal([]any{v.app.ID, v.app.Generation, g, n.Role, n.SupportsTransactions, n.Revision, id})
	return `"` + integration.Digest(string(data)) + `"`
}
func (v *externalRequest) rules(g integration.Grant, parts []string) {
	r := v.r
	batch := parts[0] == "changes"
	preview := batch && len(parts) == 2
	id := ""
	if !batch && len(parts) == 2 {
		id = parts[1]
	}
	if preview && parts[1] != "preview" || !batch && len(parts) == 2 && !integration.RuleID.MatchString(id) {
		v.fail(404, "not_found")
		return
	}
	if !g.Has("rules:read") {
		v.fail(403, "scope_denied")
		return
	}
	if id != "" && !g.Sees(id) {
		v.fail(404, "not_found")
		return
	}
	if !batch && r.Method == "GET" {
		v.audit.Action = "rules.read"
		node, _, ok := v.node(g)
		if !ok {
			return
		}
		rows := []map[string]any{}
		for _, row := range node.Rules {
			if id != "" && row.ID != id || !g.Sees(row.ID) || !bound(v.app.Entry, g, row) {
				continue
			}
			rows = append(rows, projectRule(v.app, g, node, row))
		}
		if id != "" && len(rows) == 0 {
			v.fail(404, "not_found")
			return
		}
		v.w.Header().Set("ETag", v.validator(g, node, id))
		if id != "" {
			v.send(200, rows[0])
		} else {
			v.send(200, map[string]any{"items": rows, "can_create": node.Role == "manage" && node.SupportsTransactions && g.Allows("", "rules:write")})
		}
		return
	}
	if batch && r.Method != "POST" {
		v.method("POST")
		return
	}
	if !batch && id == "" && r.Method != "POST" {
		v.method("GET, POST")
		return
	}
	if id != "" && r.Method != "PUT" && r.Method != "DELETE" && r.Method != "PATCH" {
		v.method("GET, PUT, PATCH, DELETE")
		return
	}
	if !g.Has("rules:toggle") || !batch && r.Method != "PATCH" && !g.Allows(id, "rules:write") || r.Method == "PATCH" && !g.Allows(id, "rules:toggle") {
		v.fail(403, "scope_denied")
		return
	}
	v.audit.Action = "rules." + strings.ToLower(r.Method)
	tag := r.Header.Get("If-Match")
	if tag == "" {
		v.fail(428, "if_match_required")
		return
	}
	if !strongTag.MatchString(tag) || len(r.Header.Values("If-Match")) != 1 {
		v.fail(400, "invalid_if_match")
		return
	}
	var edits ops.RuleEdits
	code := 0
	switch {
	case batch:
		v.audit.Action = "changes.commit"
		if preview {
			v.audit.Action = "changes.preview"
		}
		code = appBody(r, &edits, 256<<10)
	case r.Method == "PATCH":
		var state struct {
			Enabled *bool `json:"enabled"`
		}
		code = appBody(r, &state, 2048)
		if code == 0 && state.Enabled != nil {
			action := "disable"
			if *state.Enabled {
				action = "enable"
			}
			edits.Changes = []ops.RuleEdit{{Action: action, ID: id}}
		}
	case r.Method == "DELETE":
		if r.ContentLength != 0 {
			code = 400
		}
		edits.Changes = []ops.RuleEdit{{Action: "delete", ID: id}}
	default:
		rule := &ops.ExternalRule{}
		code = appBody(r, rule, 8192)
		action := "create"
		if r.Method == "PUT" {
			action = "update"
		}
		edits.Changes = []ops.RuleEdit{{Action: action, ID: id, Rule: rule}}
	}
	if code != 0 {
		v.fail(code, "invalid_body")
		return
	}
	if !edits.Valid() {
		v.fail(400, "invalid_changes")
		return
	}
	scope := "rules:toggle"
	ruleIDs := []string{}
	for _, e := range edits.Changes {
		need := "rules:toggle"
		if e.Action != "enable" && e.Action != "disable" {
			need = "rules:write"
			scope = need
		}
		if !g.Allows(e.ID, need) {
			v.fail(403, "scope_denied")
			return
		}
		if e.ID != "" {
			ruleIDs = append(ruleIDs, e.ID)
		}
	}
	key := r.Header.Get("Idempotency-Key")
	if !preview && (!requestKey.MatchString(key) || len(r.Header.Values("Idempotency-Key")) != 1) {
		v.fail(400, "invalid_idempotency_key")
		return
	}
	node, peer, ok := v.node(g)
	if !ok {
		return
	}
	if node.Role != "manage" {
		v.fail(403, "node_read_only")
		return
	}
	if !node.SupportsTransactions {
		v.fail(409, "upgrade_required")
		return
	}
	before := map[string]model.Rule{}
	for _, row := range node.Rules {
		before[row.ID] = row
	}
	for _, rid := range ruleIDs {
		if row, found := before[rid]; found && !bound(v.app.Entry, g, row) {
			v.fail(403, "grant_changed")
			return
		}
	}
	// Parse first, then hash the normalized intent. Replays use the original
	// If-Match condition, even after the change advanced the config revision.
	raw, _ := json.Marshal(edits)
	signature := integration.Digest(strings.Join([]string{r.Method, g.Server, id, tag, string(raw)}, "\x00"))
	previewID := integration.Digest(v.app.Generation + "/preview/" + signature)
	if batch && !preview && (len(r.Header.Values("X-Preview-ID")) != 1 || !integration.Equal(previewID, r.Header.Get("X-Preview-ID"))) {
		v.fail(400, "preview_required")
		return
	}
	op := integration.Operation{AppID: v.app.ID, Principal: v.app.Subject, Scope: scope, KeyHash: integration.Digest(v.app.ID + "\x00" + key), Signature: signature, Response: 202,
		Receipt: integration.Receipt{ID: integration.Random(16), Created: time.Now().UTC(), Server: g.Server, Action: "batch", RuleIDs: ruleIDs, Status: "pending", RuleID: id}}
	if !batch {
		op.Action = edits.Changes[0].Action
		if r.Method == "PATCH" {
			enabled := op.Action == "enable"
			op.Enabled = &enabled
		}
	}
	if !preview {
		existing, found := findOperation(v.server.apps.Read(), op)
		if found {
			v.replay(existing, op)
			return
		}
	}
	if tag != v.validator(g, node, id) {
		v.fail(412, "stale_revision")
		return
	}
	for _, rid := range ruleIDs {
		if _, found := before[rid]; !found {
			v.fail(404, "not_found")
			return
		}
	}
	if !preview {
		var prev integration.Operation
		err := v.server.apps.Update(func(st *integration.State) error {
			if a, ok := st.Apps[v.app.ID]; !ok || a.Generation != v.app.Generation {
				return integration.ErrGrant
			}
			if old, ok := findOperation(*st, op); ok {
				prev = old
				return integration.ErrSkip
			}
			if len(st.Operations) >= integration.MaxOperations {
				return integration.ErrLimit
			}
			st.Operations[op.ID] = op
			return nil
		})
		switch {
		case errors.Is(err, integration.ErrSkip):
			v.replay(prev, op)
			return
		case errors.Is(err, integration.ErrGrant):
			v.fail(403, "grant_changed")
			return
		case errors.Is(err, integration.ErrLimit):
			v.fail(429, "operation_limit")
			return
		case err != nil:
			v.fail(503, "registry_unavailable")
			return
		}
	}
	tx := ruleTransaction{ID: op.ID, Batch: edits, Preview: preview}
	var result model.RuleReceipt
	status := 403
	if v.valid() {
		if g.Server == "local" {
			result, status = v.server.commitRules(v.r.Context(), tx, node.Revision, model.Change{By: appActor(v.app), Action: "应用修改转发"})
		} else {
			encoded, _ := json.Marshal(tx)
			ctx, cancel := context.WithTimeout(v.r.Context(), 50*time.Second)
			code, response, err := v.server.Peers.ApplyRules(ctx, peer, encoded, node.Revision)
			cancel()
			status = code
			if err != nil || code == 200 && json.Unmarshal(response, &result) != nil {
				status = 502
			}
			if !preview {
				v.server.fleetCache.invalidate(g.Server)
			}
		}
	}
	if status == 200 && !validTargetResult(result, op.ID, edits, preview) {
		status = 502
	}
	if preview {
		if status != 200 {
			v.fail(statusFor(status), publicError(status, true))
			return
		}
		items := make([]map[string]any, 0, len(edits.Changes))
		for _, change := range edits.Changes {
			diff := map[string]any{"action": change.Action}
			if change.ID != "" {
				diff["id"] = change.ID
				diff["before"] = projectRule(v.app, g, node, before[change.ID])
			}
			if change.Rule != nil {
				diff["rule"] = change.Rule
			}
			items = append(items, diff)
		}
		v.send(200, map[string]any{"preview_id": previewID, "changed": result.Count, "items": items})
		return
	}
	if status == 200 {
		v.applyResult(&op, result, node, g)
	} else {
		op.Response, op.Problem, op.Status = statusFor(status), publicError(status, false), "rejected"
		if op.Response == 502 {
			op.Status = "outcome_unknown"
		}
	}
	v.saveAndRespond(op, false)
}

func statusFor(status int) int {
	switch status {
	case 400, 403, 404, 412, 429:
		return status
	}
	return 502
}
func publicError(status int, preview bool) string {
	switch status {
	case 400:
		return "change_rejected"
	case 403:
		return "grant_denied"
	case 404:
		return "not_found"
	case 412:
		return "stale_revision"
	case 429:
		return "operation_limit"
	}
	if preview {
		return "preview_unavailable"
	}
	return "outcome_unknown"
}
func validTargetResult(row model.RuleReceipt, id string, b ops.RuleEdits, preview bool) bool {
	if row.ID != id || len(row.Rules) != len(b.Changes) || row.Count < 0 || row.Count > len(row.Rules) || !configTag.MatchString(row.Revision) {
		return false
	}
	for i, r := range row.Rules {
		if !integration.RuleID.MatchString(r) || b.Changes[i].ID != "" && b.Changes[i].ID != r {
			return false
		}
	}
	if preview {
		return true
	}
	switch row.Status {
	case "applied", "saved_with_errors", "outcome_unknown", "unchanged":
		return true
	}
	return false
}
func findOperation(state integration.State, op integration.Operation) (integration.Operation, bool) {
	for _, old := range state.Operations {
		if old.AppID == op.AppID && old.Principal == op.Principal && old.KeyHash == op.KeyHash && old.Created.Add(integration.Retention).After(time.Now()) {
			return old, true
		}
	}
	return integration.Operation{}, false
}
func (v *externalRequest) applyResult(op *integration.Operation, result model.RuleReceipt, n NodeSummary, g integration.Grant) {
	n.Revision = result.Revision
	op.RuleIDs = result.Rules
	op.Changed = result.Count
	if op.Action == "create" && len(result.Rules) == 1 {
		op.RuleID = result.Rules[0]
	}
	resource := op.RuleID
	if op.Action == "delete" {
		resource = ""
	}
	op.Revision = strings.Trim(v.validator(g, n, resource), `"`)
	op.Response, op.Problem, op.Status = 200, "", result.Status
	if op.Status == "outcome_unknown" {
		op.Response, op.Problem = 502, "outcome_unknown"
	}
}
func (v *externalRequest) saveAndRespond(op integration.Operation, lookup bool) {
	err := v.server.apps.Update(func(st *integration.State) error {
		current, ok := st.Operations[op.ID]
		if !ok || current.AppID != op.AppID {
			return integration.ErrGrant
		}
		st.Operations[op.ID] = op
		return nil
	})
	if err != nil {
		v.audit.Operation = op.ID
		v.fail(502, "outcome_unknown")
		return
	}
	if !v.valid() {
		v.fail(403, "grant_changed")
		return
	}
	v.respondOperation(op, lookup)
}
func (v *externalRequest) replay(old, op integration.Operation) {
	if old.Signature != op.Signature || old.Server != op.Server {
		v.fail(409, "key_reused")
		return
	}
	v.respondOperation(old, false)
}
func (v *externalRequest) respondOperation(op integration.Operation, lookup bool) {
	v.audit.Operation = op.ID
	v.audit.Result = op.Status
	if lookup {
		v.send(200, op.Receipt)
		return
	}
	v.w.Header().Set("Location", v1Root+"/operations/"+op.ID)
	if op.Response >= 400 {
		v.fail(op.Response, op.Problem)
		return
	}
	v.send(op.Response, op.Receipt)
}
func (v *externalRequest) operation(id string) {
	op, ok := v.server.apps.Read().Operations[id]
	if !integration.ObjectID.MatchString(id) || !ok || op.AppID != v.app.ID || op.Principal != v.app.Subject || time.Since(op.Created) >= integration.Retention {
		v.fail(404, "not_found")
		return
	}
	g, ok := v.app.Grant(op.Server)
	if !ok || !g.Has(op.Scope) {
		v.fail(403, "scope_denied")
		return
	}
	for _, rid := range op.RuleIDs {
		if !g.Allows(rid, op.Scope) {
			v.fail(403, "scope_denied")
			return
		}
	}
	v.audit.Server = g.Server
	n, peer, ok := v.node(g)
	if !ok {
		return
	}
	if n.Role != "manage" {
		v.fail(403, "node_read_only")
		return
	}
	if op.Status == "outcome_unknown" {
		var result model.RuleReceipt
		if g.Server == "local" {
			result, _ = receiptOf(v.server.Engine.Store.Snapshot(), id, "local")
		} else {
			code, raw, err := v.server.Peers.RuleReceipt(v.r.Context(), peer, id)
			if err == nil && code == 200 {
				if json.Unmarshal(raw, &result) != nil {
					result = model.RuleReceipt{}
				}
			}
		}
		if result.ID == id && configTag.MatchString(result.Revision) && (result.Status == "applied" || result.Status == "saved_with_errors" || result.Status == "unchanged") {
			for _, rid := range result.Rules {
				if !integration.RuleID.MatchString(rid) || !g.Allows(rid, op.Scope) {
					v.fail(403, "scope_denied")
					return
				}
			}
			v.applyResult(&op, result, n, g)
			v.saveAndRespond(op, true)
			return
		}
	}
	v.respondOperation(op, true)
}
