package api

import (
	"net/http"
	"slices"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

func (s *Server) recoverWork(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "恢复和归档仅限本机所有者")
		return
	}
	var in struct {
		Action  string `json:"action"`
		Confirm bool   `json:"confirm"`
		Reason  string `json:"reason"`
	}
	if appBody(r, &in, 4096) != 0 || !in.Confirm || !slices.Contains([]string{"verify", "continue", "rollback", "archive"}, in.Action) ||
		!workflow.ValidText(in.Reason, 240) || in.Action == "archive" && in.Reason == "" {
		writeErr(w, 400, "请选择核对、继续、补偿或归档。归档必须填写人工核对结果。")
		return
	}
	j, e := s.flows.Get(r.PathValue("id"))
	if e != nil || j.Compact {
		writeErr(w, 404, "找不到任务")
		return
	}
	if !j.Recoverable() {
		writeErr(w, 409, "任务当前不可恢复")
		return
	}
	if in.Action == "continue" {
		if _, ok := s.principal(j); !ok || !s.approvalLive(j) || !time.Now().Before(j.Expires) {
			writeErr(w, 409, "原授权或审批已失效")
			return
		}
		for _, step := range j.Plan.Steps {
			if step.State == "sending" || step.UndoID != "" {
				writeErr(w, 409, "请先核对结果未知的步骤，已开始补偿的任务不能继续")
				return
			}
		}
	}
	if in.Action == "rollback" {
		for _, step := range j.Plan.Steps {
			if step.State == "sending" || step.Result != "" && !reversible(step) {
				writeErr(w, 409, "含结果未知或无法安全还原的步骤，请先核对")
				return
			}
		}
	}
	after, err := s.flows.Change(j.ID, expected(r), time.Now().UTC(), func(record *workflow.Job) error {
		record.Command = in.Action
		switch in.Action {
		case "archive":
			record.Status = "archived"
			record.Note = in.Reason
			record.Command = ""
		case "rollback":
			record.Status = "rolling_back"
		default:
			record.Status = "executing"
		}
		return nil
	})
	if err != nil {
		writeErr(w, flowCode(err), err.Error())
		return
	}
	_ = s.apps.Record(integration.Audit{App: j.App, Subject: "owner", Action: "job." + in.Action, Operation: j.ID, Code: 202})
	writeJSON(w, 202, after.Summary)
	s.wakeJobs()
}

func reversible(step workflow.Step) bool {
	if len(step.Actual) != len(step.Batch.Changes) {
		return false
	}
	for _, e := range step.Batch.Changes {
		if e.Action == "delete" {
			return false
		}
	}
	return true
}
func inverse(step workflow.Step) workflow.Step {
	out := workflow.Step{Server: step.Server, Revision: step.Result, Transaction: step.UndoID, Before: step.Actual}
	for i, e := range step.Batch.Changes {
		op := ops.RuleEdit{ID: step.RuleIDs[i], Action: "delete"}
		if e.Action != "create" {
			op.Action = "update"
			op.Rule = ops.External(step.Before[i])
		}
		out.Batch.Changes = append(out.Batch.Changes, op)
	}
	return out
}
func (x *jobRun) rollback(send bool) {
	if x.job.Status != "rolling_back" && !x.change(func(j *workflow.Job) { j.Status = "rolling_back" }) {
		return
	}
	fail := func(code string) { x.finish("rollback_failed", code) }
	// Touch nothing until all known steps have an inverse and an unchanged
	// after-image. A deleted rule cannot safely be recreated with a new ID.
	for _, step := range x.job.Plan.Steps {
		if step.State == "sending" {
			fail("receipt_missing")
			return
		}
		if step.Result == "" || step.UndoID != "" {
			continue
		}
		if !reversible(step) {
			fail("not_reversible")
			return
		}
		n, _, code := x.s.loadNode(x.ctx, step.Server)
		if code != 200 || n.Role != "manage" {
			fail("server_unavailable")
			return
		}
		if !safeUndo(n, step) {
			fail("configuration_drift")
			return
		}
	}
	for i := len(x.job.Plan.Steps) - 1; i >= 0; i-- {
		step := x.job.Plan.Steps[i]
		if step.Result == "" || step.State == "rolled_back" {
			continue
		}
		n, peer, code := x.s.loadNode(x.ctx, step.Server)
		if code != 200 || n.Role != "manage" {
			fail("server_unavailable")
			return
		}
		var receipt model.RuleReceipt
		if step.UndoID != "" {
			res, ok := x.s.lookupReceipt(x.ctx, step.Server, peer, step.UndoID)
			if !ok {
				fail("undo_receipt_missing")
				return
			}
			receipt = res
		} else {
			if !send {
				fail("reconciliation_required")
				return
			}
			if !safeUndo(n, step) {
				fail("configuration_drift")
				return
			}
			if x.s.flows.Ready() != nil {
				fail("insufficient_storage")
				return
			}
			if !x.change(func(j *workflow.Job) { j.Plan.Steps[i].UndoID = integration.Random(16) }) {
				return
			}
			step = x.job.Plan.Steps[i]
			back := inverse(step)
			p := x.s.panelPrincipal(model.Operator{ID: "owner", Role: "admin"})
			res, code := x.s.deviceTx(x.ctx, p, step.Server, peer, ruleTransaction{ID: back.Transaction, Batch: back.Batch}, back.Revision)
			if code != 200 {
				fail("undo_unconfirmed")
				return
			}
			receipt = res
		}
		back := inverse(step)
		if !stepReceipt(back, receipt) {
			fail("undo_unconfirmed")
			return
		}
		restored, _, status := x.s.loadNode(x.ctx, step.Server)
		back.RuleIDs, back.Result = receipt.Rules, receipt.Revision
		if _, ok := verifyChanges(restored, back); !ok || status != 200 || restored.FirewallError != "" || restored.RealmError != "" {
			fail("undo_readback_failed")
			return
		}
		if !x.change(func(j *workflow.Job) {
			j.Plan.Steps[i].State = "rolled_back"
			j.Plan.Steps[i].UndoRevision = receipt.Revision
		}) {
			return
		}
	}
	x.finish("rolled_back", "")
}
func safeUndo(n NodeSummary, step workflow.Step) bool {
	if n.Revision != step.Result || !reversible(step) {
		return false
	}
	actual := ruleMap(n)
	for _, r := range step.Actual {
		if r.ID == "" || ops.RuleRevision(actual[r.ID]) != ops.RuleRevision(r) {
			return false
		}
	}
	return true
}
