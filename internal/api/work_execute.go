package api

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

// Cleanup cannot be held up by a deployment to a slow or offline peer.
func (s *Server) maintenance(ctx context.Context) {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for ctx.Err() == nil {
		s.sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func (s *Server) sweep(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	now := time.Now().UTC()
	s.expiringEvents(now)
	_, _ = s.cleanup(now, false)
}
func (s *Server) cleanup(now time.Time, history bool) (workflow.Cleanup, error) {
	result, err := s.flows.Clean(now, history)
	s.notifyExpired()
	if err != nil {
		return result, err
	}
	if files, ok := s.Engine.Store.(interface {
		Reclaim(time.Time) (int64, error)
	}); ok {
		size, err := files.Reclaim(now)
		result.Freed += size
		if err != nil {
			result.Failed = true
		}
	}
	if err := s.apps.Collect(now); err != nil {
		result.Failed = true
	}
	s.flows.NoteCleanup(result)
	if result.Failed {
		return result, workflow.ErrStore
	}
	return result, nil
}
func (s *Server) notifyExpired() {
	for _, row := range s.flows.TakeExpired() {
		s.jobEvent(workflow.Job{Summary: row})
	}
}

type jobRun struct {
	claim *workflow.CatalogReservation
	s     *Server
	ctx   context.Context
	job   workflow.Job
	app   integration.Principal
	nodes map[string]NodeSummary
}

func (x *jobRun) change(fn func(*workflow.Job)) bool {
	next, err := x.s.flows.Change(x.job.ID, x.job.Revision, time.Now().UTC(), func(j *workflow.Job) error {
		fn(j)
		return nil
	})
	if err != nil {
		return false
	}
	x.job = next
	return true
}
func (x *jobRun) finish(status, reason string) {
	if x.change(func(j *workflow.Job) { j.Status, j.Reason, j.Command = status, reason, "" }) {
		x.s.jobEvent(x.job)
	}
}
func (x *jobRun) stop(reason string) {
	for _, step := range x.job.Plan.Steps {
		if step.State == "sending" {
			x.finish("outcome_unknown", reason)
			return
		}
	}
	for _, step := range x.job.Plan.Steps {
		if step.Result != "" {
			x.finish("partial", reason)
			return
		}
	}
	if reason == "stale_revision" || reason == "stale_preview" || reason == "authorization_changed" || reason == "configuration_drift" {
		x.finish("conflict", reason)
	} else {
		x.finish("failed", reason)
	}
}
func (x *jobRun) valid() bool {
	_, ok := x.s.principal(x.job)
	return ok && x.s.approvalLive(x.job) && time.Now().Before(x.job.Expires) && x.ctx.Err() == nil
}
func (s *Server) executeJob(parent context.Context, id, mode string) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Minute)
	defer cancel()
	j, e := s.flows.Get(id)
	if e != nil || j.Compact || j.Status == "pending" || !j.Active() && !j.Recoverable() {
		return
	}
	release, acquired := s.flowWrite.acquire(ctx, j.Servers...)
	if !acquired {
		return
	}
	defer release()
	// Reading a route may have waited for a previous writer or an owner
	// changing that device's policy. Never act on a superseded record.
	if live, err := s.flows.Get(id); err != nil || live.Revision != j.Revision {
		return
	}
	x := jobRun{s: s, ctx: ctx, job: j, nodes: map[string]NodeSummary{}}
	if s.flows.Read().Applied[id] {
		x.finish("success", "")
		return
	}
	undo := j.Status == "rolling_back" || mode == "rollback"
	for _, step := range j.Plan.Steps {
		if step.UndoID != "" {
			undo = true
		}
	}
	if undo {
		x.rollback(mode == "rollback")
		return
	}
	if mode == "start" {
		if j.Status != "approved" {
			return
		}
		p, bad := s.revalidate(ctx, j)
		if bad != nil {
			x.stop(bad.Code)
			return
		}
		if !s.approvalLive(j) {
			x.stop("authorization_changed")
			return
		}
		x.app = p
	} else {
		if j.Status == "approved" {
			return
		}
		x.app, _ = s.principal(j)
	}
	if mode != "verify" {
		x.claim, e = s.flows.Reserve(j.Plan)
		if e != nil {
			x.stop(e.Error())
			return
		}
		defer x.claim.Release()
	}
	if j.Status != "executing" && !x.change(func(j *workflow.Job) { j.Status = "executing"; j.Reason = "" }) {
		return
	}
	for i := range x.job.Plan.Steps {
		if !x.forward(i, mode != "verify") {
			return
		}
	}
	if !x.valid() {
		x.stop("authorization_changed")
		return
	}
	if reason := x.readBack(); reason != "" {
		x.stop(reason)
		return
	}
	if !x.valid() {
		x.stop("authorization_changed")
		return
	}
	if err := x.publish(); err != nil {
		x.stop(err.Error())
		return
	}
	x.finish("success", "")
	x.s.routeHealth.enqueue(j.Paths, x.s.flows.Limits())
}
func (s *Server) lookupReceipt(ctx context.Context, id string, peer model.LinkedServer, tx string) (model.RuleReceipt, bool) {
	if id == "local" {
		return receiptOf(s.Engine.Store.Snapshot(), tx, "local")
	}
	code, raw, e := s.Peers.RuleReceipt(ctx, peer, tx)
	var r model.RuleReceipt
	ok := e == nil && code == 200 && json.Unmarshal(raw, &r) == nil && r.ID == tx
	return r, ok
}
func stepReceipt(step workflow.Step, r model.RuleReceipt) bool {
	raw, _ := json.Marshal(step.Batch)
	return validTargetResult(r, step.Transaction, step.Batch, false) && r.RequestHash == integration.Digest(step.Revision+string(raw))
}
func (x *jobRun) forward(i int, send bool) bool {
	step := x.job.Plan.Steps[i]
	if step.State == "verified" {
		// Recovery may already have issued a later cleanup on this same
		// device. Only that later receipt can explain the current revision.
		for _, next := range x.job.Plan.Steps[i+1:] {
			if next.Server == step.Server && (next.State == "sending" || next.Result != "") {
				return true
			}
		}
	}
	if step.Result == "" && step.State != "sending" {
		for _, prior := range x.job.Plan.Steps[:i] {
			if prior.Server != step.Server {
				continue
			}
			if prior.State != "verified" || prior.Result == "" {
				x.stop("reconciliation_required")
				return false
			}
			step.Revision = prior.Result
		}
	}
	n, peer, code := x.s.loadNode(x.ctx, step.Server)
	if code != 200 || n.Role != "manage" {
		x.stop("server_unavailable")
		return false
	}
	if step.State == "verified" {
		if n.Revision != step.Result {
			x.stop("configuration_drift")
			return false
		}
		x.nodes[step.Server] = n
		return true
	}
	if step.Result == "" {
		var receipt model.RuleReceipt
		if step.State == "sending" {
			var found bool
			receipt, found = x.s.lookupReceipt(x.ctx, step.Server, peer, step.Transaction)
			if !found || !stepReceipt(step, receipt) {
				x.stop("receipt_missing")
				return false
			}
		} else {
			if !send {
				x.stop("reconciliation_required")
				return false
			}
			if !x.valid() {
				x.stop("authorization_changed")
				return false
			}
			if n.Revision != step.Revision {
				x.stop("stale_revision")
				return false
			}
			if !x.profilesMatch() {
				x.stop("stale_preview")
				return false
			}
			if x.s.flows.Ready() != nil {
				x.stop("insufficient_storage")
				return false
			}
			if !x.change(func(j *workflow.Job) {
				v := &j.Plan.Steps[i]
				v.State = "sending"
				v.Revision = step.Revision
				if v.Transaction == "" {
					v.Transaction = integration.Random(16)
				}
			}) {
				return false
			}
			step = x.job.Plan.Steps[i]
			if !x.valid() {
				x.refused(i, "authorization_changed")
				return false
			}
			receipt, code = x.s.deviceTx(x.ctx, x.app, step.Server, peer, ruleTransaction{ID: step.Transaction, Batch: step.Batch}, step.Revision)
			if code != 200 {
				if statusFor(code) == 502 {
					x.stop("outcome_unknown")
				} else {
					x.refused(i, publicError(code, false))
				}
				return false
			}
			if !stepReceipt(step, receipt) {
				x.stop("unverified_receipt")
				return false
			}
		}
		if !x.change(func(j *workflow.Job) {
			v := &j.Plan.Steps[i]
			v.RuleIDs = receipt.Rules
			v.Result = receipt.Revision
			v.State = "saved"
			v.Reason = receipt.Status
		}) {
			return false
		}
		step = x.job.Plan.Steps[i]
		n, _, code = x.s.loadNode(x.ctx, step.Server)
		if code != 200 || n.Role != "manage" {
			x.stop("readback_unavailable")
			return false
		}
	}
	actual, ok := verifyChanges(n, step)
	if !ok {
		x.stop("configuration_drift")
		return false
	}
	unhealthy := n.RealmError != "" || n.FirewallError != "" || step.Reason == "saved_with_errors" && send && x.job.Reason == ""
	if !x.change(func(j *workflow.Job) {
		v := &j.Plan.Steps[i]
		v.Actual = actual
		if unhealthy {
			v.State = "saved"
			v.Reason = "sync_failed"
		} else {
			v.State = "verified"
			v.Reason = ""
		}
	}) {
		return false
	}
	if unhealthy {
		x.stop("sync_failed")
		return false
	}
	x.nodes[step.Server] = n
	return true
}
func (x *jobRun) refused(index int, reason string) {
	if x.change(func(j *workflow.Job) { j.Plan.Steps[index].State = "refused"; j.Plan.Steps[index].Reason = reason }) {
		x.stop(reason)
	}
}
func verifyChanges(n NodeSummary, step workflow.Step) ([]model.Rule, bool) {
	if n.Revision != step.Result || len(step.RuleIDs) != len(step.Batch.Changes) || len(step.Before) != len(step.RuleIDs) {
		return nil, false
	}
	rows := ruleMap(n)
	actual := make([]model.Rule, len(step.RuleIDs))
	for i, e := range step.Batch.Changes {
		id := step.RuleIDs[i]
		row, ok := rows[id]
		if e.Action == "delete" {
			if ok {
				return nil, false
			}
			continue
		}
		want := desired(step.Before[i], e)
		if !ok || row.Created == "" || !sameEndpoint(row, want) || row.Name != want.Name || e.Action != "create" && row.Created != want.Created {
			return nil, false
		}
		actual[i] = row
	}
	return actual, true
}
func (x *jobRun) profilesMatch() bool {
	c := x.s.flows.Read()
	for _, pin := range x.job.Plan.Pins {
		if workflow.Hash(c.Profiles[pin.Server]) != pin.Profile {
			return false
		}
	}
	return true
}
func (x *jobRun) readBack() string {
	if !x.profilesMatch() {
		return "stale_preview"
	}
	for _, pin := range x.job.Plan.Pins {
		rev := pin.Revision
		for _, step := range x.job.Plan.Steps {
			if step.Server == pin.Server {
				rev = step.Result
			}
		}
		n, _, status := x.s.loadNode(x.ctx, pin.Server)
		if status != 200 || n.Role != "manage" {
			return "readback_unavailable"
		}
		if n.Revision != rev {
			return "configuration_drift"
		}
		if n.RealmError != "" || n.FirewallError != "" {
			return "sync_failed"
		}
		x.nodes[pin.Server] = n
	}
	return ""
}

func materialize(j *workflow.Job, nodes map[string]NodeSummary) error {
	byServer := map[string]map[string]model.Rule{}
	for id, n := range nodes {
		byServer[id] = ruleMap(n)
	}
	for i := range j.Plan.Bindings {
		p := j.Plan.Bindings[i].After
		if p == nil {
			continue
		}
		for hi := range p.Hops {
			h := &p.Hops[hi]
			if synthetic(h.Rule) {
				idx, err := strconv.Atoi(strings.TrimPrefix(h.Rule, "@"))
				if err != nil || idx < 0 {
					return workflow.ErrConflict
				}
				for _, step := range j.Plan.Steps {
					if step.Server == h.Server && idx < len(step.RuleIDs) {
						h.Rule = step.RuleIDs[idx]
						break
					}
				}
			}
			r, ok := byServer[h.Server][h.Rule]
			if !ok || r.ListenPort != h.Port || r.ListenAddr != h.Listen || r.RemoteHost != h.Host || r.RemotePort != h.Remote || r.Enabled != p.Enabled || r.TCP != p.TCP || r.UDP != p.UDP {
				return workflow.ErrConflict
			}
			h.Fingerprint = workflow.Fingerprint(r)
		}
		p.Updated = time.Now().UTC()
		if p.Created.IsZero() {
			p.Created = p.Updated
		}
		p.Revision = ""
		p.Revision = workflow.Hash(*p)
	}
	return nil
}
func (x *jobRun) publish() error {
	if err := materialize(&x.job, x.nodes); err != nil {
		return err
	}
	j := x.job
	if !x.change(func(record *workflow.Job) { record.Plan.Bindings = j.Plan.Bindings }) {
		return workflow.ErrStore
	}
	update := x.s.flows.Update
	if x.claim != nil {
		update = x.claim.Publish
	}
	return update(func(c *workflow.Catalog) error {
		if err := c.CheckRouting(j.Plan.Bindings, nil); err != nil {
			return err
		}
		for _, pin := range j.Plan.Pins {
			if workflow.Hash(c.Profiles[pin.Server]) != pin.Profile {
				return workflow.ErrConflict
			}
		}
		for _, step := range j.Plan.Steps {
			if err := saveOrigins(c, x.app.Application, step.Server, step.Batch, step.RuleIDs, x.nodes[step.Server], len(j.Plan.Bindings) > 0); err != nil {
				return err
			}
		}
		for _, v := range j.Plan.Bindings {
			if v.Before != nil && c.Paths[v.Before.ID].Revision != v.Before.Revision {
				return workflow.ErrConflict
			}
			if v.After != nil {
				if v.Before == nil && c.Paths[v.After.ID].ID != "" {
					return workflow.ErrConflict
				}
				c.Paths[v.After.ID] = *v.After
			} else {
				delete(c.Paths, v.Before.ID)
				for id, pt := range c.Points {
					if pt.Path == v.Before.ID {
						delete(c.Points, id)
					}
				}
			}
		}
		c.Applied[j.ID] = true
		return nil
	})
}
