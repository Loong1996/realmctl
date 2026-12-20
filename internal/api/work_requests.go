package api

import (
	"slices"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

func (v *externalRequest) workflowRoute(parts []string) bool {
	if len(parts) < 1 {
		return false
	}
	base := parts[0]
	switch base {
	case "paths", "proposals", "changes":
	default:
		return false
	}
	r := v.r
	if base == "proposals" {
		if len(parts) == 1 && r.Method == "GET" {
			v.myJobs()
			return true
		}
		if len(parts) >= 2 && integration.ObjectID.MatchString(parts[1]) {
			if len(parts) == 2 {
				v.myJob(parts[1], false)
				return true
			}
			if len(parts) == 3 && parts[2] == "cancel" {
				v.cancelJob(parts[1])
				return true
			}
		}
	}
	if base == "paths" && r.Method == "GET" && len(parts) <= 2 {
		id := ""
		if len(parts) == 2 {
			id = parts[1]
		}
		v.paths(id)
		return true
	}
	if len(parts) == 1 || len(parts) == 2 && parts[1] == "preview" {
		if r.Method != "POST" {
			v.method("POST")
			return true
		}
		v.submit(base, len(parts) == 2, "")
		return true
	}
	if base == "paths" && len(parts) == 2 && integration.ObjectID.MatchString(parts[1]) {
		if r.Method != "DELETE" && r.Method != "PUT" {
			v.method("GET, PUT, DELETE")
			return true
		}
		v.submit(base, false, parts[1])
		return true
	}
	v.fail(404, "not_found")
	return true
}
func (v *externalRequest) submit(base string, preview bool, id string) {
	s, r, p := v.server, v.r, v.app
	v.audit.Action = base + ".submit"
	if preview {
		v.audit.Action = base + ".preview"
	}
	if base == "proposals" && !slices.Contains(p.Scopes, "proposals:submit") || base == "paths" && !slices.Contains(p.Scopes, "paths:write") {
		v.fail(403, "scope_denied")
		return
	}
	l := s.flows.Limits()
	var in workflow.Intent
	code := 0
	if id != "" {
		edit := workflow.PathEdit{Action: "delete", ID: id}
		if r.Method == "PUT" {
			edit.Action = "update"
			edit.Spec = &workflow.Spec{}
			code = appBody(r, edit.Spec, int64(l.BodyBytes))
		} else if r.ContentLength != 0 {
			code = 400
		}
		in.Paths = []workflow.PathEdit{edit}
	} else {
		code = appBody(r, &in, int64(l.BodyBytes))
	}
	if code != 0 {
		v.fail(code, "invalid_body")
		return
	}
	if base == "paths" && len(in.Paths) == 0 {
		v.fail(400, "invalid_path")
		return
	}
	if problem := canonicalIntent(&in, l); problem != nil {
		v.fail(problem.Status, problem.Code)
		return
	}
	now := time.Now().UTC()
	hash := workflow.Hash(in)
	key, signature, token := "", "", ""
	if !preview {
		requestID := r.Header.Get("Idempotency-Key")
		if !requestKey.MatchString(requestID) || len(r.Header.Values("Idempotency-Key")) != 1 {
			v.fail(400, "invalid_idempotency_key")
			return
		}
		token = r.Header.Get("X-Preview-ID")
		tag := r.Header.Get("If-Match")
		if tag == "" {
			v.fail(428, "if_match_required")
			return
		}
		if !strongTag.MatchString(tag) || len(r.Header.Values("If-Match")) != 1 || len(r.Header.Values("X-Preview-ID")) != 1 || !configTag.MatchString(token) || tag != `"`+token+`"` {
			v.fail(400, "preview_required")
			return
		}
		key = integration.Digest(p.ID + "\x00" + requestID)
		signature = workflow.Hash([]any{r.Method, base, id, token, hash, identity(p)})
		release, acquired := s.flowWrite.acquire(r.Context(), "key:"+key)
		if !acquired {
			v.fail(503, "write_interrupted")
			return
		}
		defer release()
		defer s.notifyExpired()
		if old, ok, e := s.flows.Replay(p.ID, key, signature, now); e != nil {
			v.flowError(e)
			return
		} else if ok {
			if !s.grantedJob(p, old, false) {
				v.fail(403, "grant_changed")
				return
			}
			v.respondJob(old, true)
			return
		}
		for _, op := range s.apps.Read().Operations {
			if op.AppID == p.ID && op.KeyHash == key && (now.Before(op.Created.Add(integration.Retention)) || op.Status == "outcome_unknown" || op.Status == "pending") {
				v.fail(409, "key_reused")
				return
			}
		}
	}
	cost := 0
	for _, set := range in.Rules {
		cost += len(set.Changes)
	}
	for _, x := range in.Paths {
		if x.Spec == nil {
			cost++
		} else {
			cost += len(x.Spec.Hops)
		}
	}
	if !preview {
		release, ok := v.admitWrite(min(128, cost))
		if !ok {
			return
		}
		defer release()
	}
	if !v.valid() {
		v.fail(401, "invalid_token")
		return
	}
	// A preview does not reserve a listener. An identical pending intent
	// rechecks its own reservations without hiding other clients' claims.
	prior := s.flows.Existing(identity(p), hash)
	job, bad := s.compile(r.Context(), p, in, prior)
	if bad != nil {
		v.fail(bad.Status, bad.Code)
		return
	}
	if !v.valid() {
		v.fail(401, "invalid_token")
		return
	}
	canSubmit := true
	for _, server := range job.Servers {
		g, ok := p.Grant(server)
		canSubmit = canSubmit && g.Has("proposals:submit") && g.Has("proposals:read")
		if !ok || (base == "proposals" || job.Approval) && !canSubmit {
			v.fail(403, "scope_denied")
			return
		}
	}
	if preview {
		v.w.Header().Set("ETag", `"`+job.Baseline+`"`)
		out := showJob(job, &p, true)
		out["preview_id"] = job.Baseline
		out["requires_approval"] = job.Approval
		out["can_execute"] = !job.Approval
		out["can_submit"] = canSubmit
		v.send(200, out)
		return
	}
	if job.Approval && base != "proposals" {
		v.fail(403, "approval_required")
		return
	}
	if token != job.Baseline {
		v.fail(412, "stale_preview")
		return
	}
	job.Approval = base == "proposals"
	if !v.valid() {
		v.fail(401, "invalid_token")
		return
	}
	saved, duplicate, e := s.flows.Admit(job, key, signature, time.Now().UTC())
	if e != nil {
		v.flowError(e)
		return
	}
	v.audit.Operation = saved.ID
	if !duplicate {
		s.jobEvent(saved)
		if saved.Status == "approved" {
			s.wakeJobs()
		}
	}
	v.respondJob(saved, duplicate)
}
func (v *externalRequest) respondJob(j workflow.Job, duplicate bool) {
	v.audit.Operation = j.ID
	v.audit.Result = j.Status
	v.w.Header().Set("Location", v1Root+"/operations/"+j.ID)
	v.w.Header().Set("ETag", `"`+j.Revision+`"`)
	out := showJob(j, &v.app, false)
	out["duplicate"] = duplicate
	v.send(202, out)
}
func (s *Server) grantedJob(p integration.Principal, j workflow.Job, proposal bool) bool {
	if p.ID != j.App || p.Tenant != j.Tenant || p.Subject != j.Subject || p.Generation != j.Identity.Generation {
		return false
	}
	if p.Source == "oauth" && (j.Identity.Family != p.Family || j.Boundary() != workflow.Hash(identity(p))) {
		return false
	}
	for _, id := range j.Servers {
		g, ok := p.Grant(id)
		if !ok || !s.flows.Read().Enabled(g) || proposal && !g.Has("proposals:read") || j.PathCount > 0 && !g.Has("paths:read") || j.PathCount == 0 && !g.Has("rules:read") {
			return false
		}
	}
	return true
}
func (v *externalRequest) myJobs() {
	v.audit.Action = "proposals.list"
	if !slices.Contains(v.app.Scopes, "proposals:read") {
		v.fail(403, "scope_denied")
		return
	}
	p, ok := v.page()
	if !ok {
		return
	}
	since, e := time.Parse(time.RFC3339Nano, p.Since)
	if p.Since != "" && e != nil {
		v.fail(400, "invalid_since")
		return
	}
	items := []map[string]any{}
	for _, row := range v.server.flows.List() {
		if !row.Approval || row.App != v.app.ID || row.Tenant != v.app.Tenant || row.Subject != v.app.Subject || !row.Updated.After(since) {
			continue
		}
		if v.server.flows.Visible(row.ID, identity(v.app)) && v.canReadSummary(row) {
			items = append(items, showJob(workflow.Job{Summary: row}, &v.app, false))
		}
	}
	v.send(200, pageOf(items, p))
}
func (v *externalRequest) canReadSummary(row workflow.Summary) bool {
	for _, id := range row.Servers {
		g, ok := v.app.Grant(id)
		if !ok || !g.Has("proposals:read") || !v.server.flows.Read().Enabled(g) || row.PathCount > 0 && !g.Has("paths:read") || row.PathCount == 0 && !g.Has("rules:read") {
			return false
		}
	}
	return true
}
func (v *externalRequest) myJob(id string, op bool) {
	v.audit.Action = "proposals.read"
	if op {
		v.audit.Action = "operation"
	}
	if v.r.Method != "GET" {
		v.method("GET")
		return
	}
	j, err := v.server.flows.Get(id)
	if err != nil || !op && (!j.Approval || j.Compact) || !v.server.grantedJob(v.app, j, !op) {
		v.fail(404, "not_found")
		return
	}
	v.audit.Operation = j.ID
	v.w.Header().Set("ETag", `"`+j.Revision+`"`)
	v.send(200, showJob(j, &v.app, true))
}
func (v *externalRequest) cancelJob(id string) {
	v.audit.Action = "proposals.cancel"
	if v.r.Method != "POST" {
		v.method("POST")
		return
	}
	s := v.server
	j, e := s.flows.Get(id)
	if e != nil || !j.Approval || !s.grantedJob(v.app, j, true) {
		v.fail(404, "not_found")
		return
	}
	for _, sid := range j.Servers {
		g, _ := v.app.Grant(sid)
		if !g.Has("proposals:cancel") {
			v.fail(403, "scope_denied")
			return
		}
	}
	if v.r.ContentLength != 0 {
		if code := appBody(v.r, &struct{}{}, 512); code != 0 {
			v.fail(code, "invalid_body")
			return
		}
	}
	if j.Status == "cancelled" {
		v.send(200, showJob(j, &v.app, false))
		return
	}
	if !strongTag.MatchString(v.r.Header.Get("If-Match")) || len(v.r.Header.Values("If-Match")) != 1 {
		v.fail(428, "if_match_required")
		return
	}
	if !v.valid() {
		v.fail(401, "invalid_token")
		return
	}
	final, err := s.flows.Change(id, expected(v.r), time.Now().UTC(), func(current *workflow.Job) error {
		if current.Status != "pending" {
			return workflow.ErrStage
		}
		current.Status = "cancelled"
		return nil
	})
	if err != nil {
		v.flowError(err)
		return
	}
	s.jobEvent(final)
	v.audit.Operation = id
	v.send(200, showJob(final, &v.app, false))
}

// Never serialize the journal itself. This view excludes authorization
// generations, receipt digests, private source policies and idempotency keys.
func showJob(j workflow.Job, app *integration.Principal, details bool) map[string]any {
	out := map[string]any{"server_ids": j.Servers, "path_ids": append([]string{}, j.Paths...), "actions": j.Actions, "path_count": j.PathCount, "requires_approval": j.Approval}
	if j.ID != "" {
		out["id"], out["operation_id"], out["revision"], out["status"] = j.ID, j.ID, j.Revision, j.Status
		out["created_at"], out["updated_at"], out["expires_at"] = j.Created, j.Updated, j.Expires
		if j.ReservedUntil != nil {
			out["reserved_until"] = j.ReservedUntil
		}
		if j.Reason != "" {
			out["code"] = j.Reason
		}
		if j.Note != "" && (app == nil || j.Decided != nil && j.Status != "archived") {
			out["review_note"] = j.Note
		}
		if j.Decided != nil {
			out["decided_at"] = j.Decided
		}
	}
	if app == nil {
		out["app_id"], out["tenant"], out["subject"], out["source"], out["reviewer"] = j.App, j.Tenant, j.Subject, j.Source, j.Actor
	}
	if !details || j.Compact {
		return out
	}
	out["reused"] = j.Plan.Reused
	out["affected_paths"] = append([]string{}, j.Plan.Impact...)
	steps := []any{}
	for _, step := range j.Plan.Steps {
		rows := []any{}
		for i, edit := range step.Batch.Changes {
			row := map[string]any{"action": edit.Action, "id": edit.ID}
			show := true
			if app != nil {
				g, _ := app.Grant(step.Server)
				show = g.Has("targets:read")
			}
			if i < len(step.Before) && step.Before[i].ID != "" {
				row["before"] = expose(step.Before[i], show)
			}
			if edit.Action != "delete" && i < len(step.Before) {
				row["after"] = expose(desired(step.Before[i], edit), show)
			}
			if i < len(step.RuleIDs) {
				row["rule_id"] = step.RuleIDs[i]
			}
			rows = append(rows, row)
		}
		steps = append(steps, map[string]any{"server_id": step.Server, "status": step.State, "operation_id": step.Transaction, "code": step.Reason, "changes": rows})
	}
	out["steps"] = steps
	changes := []any{}
	for _, diff := range j.Plan.Bindings {
		row := map[string]any{"action": diff.Action}
		if diff.Before != nil {
			row["before"] = showPath(*diff.Before, app)
		}
		if diff.After != nil {
			row["after"] = showPath(*diff.After, app)
		}
		changes = append(changes, row)
	}
	out["bindings"] = changes
	return out
}
func expose(r model.Rule, targets bool) any {
	if targets {
		return ops.External(r)
	}
	return map[string]any{"name": r.Name, "listen_port": r.ListenPort, "tcp": r.TCP, "udp": r.UDP, "enabled": r.Enabled}
}
