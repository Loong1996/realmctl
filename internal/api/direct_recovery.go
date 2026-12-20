package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

// Leave headroom for persistent application registrations, delivery queues,
// OAuth refresh and completed receipts even if many legacy writes go offline.
func roomForOperation(st *integration.State, op integration.Operation) bool {
	own, tenant := 0, 0
	raw, _ := json.Marshal(op)
	total, ownBytes, tenantBytes := len(raw), len(raw), len(raw)
	for _, other := range st.Operations {
		b, _ := json.Marshal(other)
		total += len(b)
		if other.AppID == op.AppID {
			own++
			ownBytes += len(b)
		}
		tenantID := other.Tenant
		if tenantID == "" {
			tenantID = st.Apps[other.AppID].Tenant
		}
		if tenantID == op.Tenant {
			tenant++
			tenantBytes += len(b)
		}
	}
	return len(st.Operations) < integration.MaxOperations && own < 256 && tenant < 1024 && total <= 24<<20 && ownBytes <= 8<<20 && tenantBytes <= 16<<20
}

func validDirectReceipt(op integration.Operation, r model.RuleReceipt) bool {
	if r.ID != op.ID || !configTag.MatchString(r.Revision) || r.Status != "applied" && r.Status != "saved_with_errors" && r.Status != "unchanged" {
		return false
	}
	if op.RequestHash != "" && r.RequestHash != op.RequestHash {
		return false
	}
	return len(op.Edits) == 0 || validTargetResult(r, op.ID, ops.RuleEdits{Changes: op.Edits}, false)
}

type openReceipt struct {
	integration.Receipt
	App         string `json:"app_id"`
	RevisionTag string `json:"receipt_version"`
}

func uncertain(op integration.Operation) bool {
	return op.Status == "outcome_unknown" || op.Status == "pending" && time.Since(op.Created) > 2*time.Minute
}
func (s *Server) directReceipts(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可核对单机回执")
		return
	}
	rows := []openReceipt{}
	for _, op := range s.apps.Read().Operations {
		if uncertain(op) {
			rows = append(rows, openReceipt{op.Receipt, op.AppID, workflow.Hash(op)})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Created.Equal(rows[j].Created) {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].Created.Before(rows[j].Created)
	})
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	writeJSON(w, 200, pageOf(rows, pageRequest{Offset: max(0, offset), Limit: 25}))
}

// The owner can confirm an old transaction even after the application's key
// has been revoked. This endpoint never dispatches a transaction or grants
// access. A human archive marks uncertainty explicitly and retains replay
// protection until the original key deadline.
func (s *Server) directRecovery(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可核对单机回执")
		return
	}
	var req struct {
		Action  string `json:"action"`
		Reason  string `json:"reason"`
		Confirm bool   `json:"confirm"`
	}
	if appBody(r, &req, 2048) != 0 || !req.Confirm || !workflow.ValidText(req.Reason, 240) || req.Action != "verify" && req.Action != "archive" || req.Action == "archive" && req.Reason == "" {
		writeErr(w, 400, "请确认核对或填写人工归档意见")
		return
	}
	id := r.PathValue("id")
	op, ok := s.apps.Read().Operations[id]
	if !ok || !uncertain(op) {
		writeErr(w, 404, "没有待核对回执")
		return
	}
	release, ok := s.flowWrite.acquire(r.Context(), op.Server)
	if !ok {
		writeErr(w, 503, "核对中断")
		return
	}
	defer release()
	tag := expected(r)
	if current, ok := s.apps.Read().Operations[id]; !ok || !uncertain(current) || tag != workflow.Hash(current) || tag != workflow.Hash(op) {
		writeErr(w, 412, "回执已变化，请刷新")
		return
	}
	if req.Action == "archive" {
		op.Status, op.Response, op.Problem, op.ArchiveNote = "archived", 409, "outcome_archived", req.Reason
	} else {
		n, peer, code := s.loadNode(r.Context(), op.Server)
		if code != 200 || n.Role != "manage" {
			writeErr(w, 503, "管理连接暂不可用")
			return
		}
		rec, ok := s.lookupReceipt(r.Context(), op.Server, peer, id)
		if !ok || !validDirectReceipt(op, rec) || n.Revision != rec.Revision {
			writeErr(w, 409, "未找到可与当前配置核对的原始回执。请逐台人工核对，禁止重发。")
			return
		}
		if len(op.Edits) > 0 {
			if op.Tenant == "" {
				writeErr(w, 409, "旧记录缺少租户信息，请人工核对")
				return
			}
			app := integration.Application{ID: op.AppID}
			app.Tenant = op.Tenant
			if err := s.flows.Update(func(c *workflow.Catalog) error {
				return saveOrigins(c, app, op.Server, ops.RuleEdits{Changes: op.Edits}, rec.Rules, n, false)
			}); err != nil {
				writeErr(w, 409, "归属无法自动核对，请人工检查")
				return
			}
		}
		op.Status, op.Response, op.Problem = rec.Status, 200, ""
		op.RuleIDs, op.Changed = rec.Rules, rec.Count
		if op.Action == "create" && len(rec.Rules) == 1 {
			op.RuleID = rec.Rules[0]
		}
	}
	op.Edits = nil
	if err := s.apps.Update(func(st *integration.State) error {
		cur, ok := st.Operations[id]
		if !ok || !uncertain(cur) || workflow.Hash(cur) != tag {
			return workflow.ErrConflict
		}
		st.Operations[id] = op
		return nil
	}); err != nil {
		writeErr(w, 409, "保存回执失败，请刷新核对")
		return
	}
	_ = s.apps.Record(integration.Audit{App: op.AppID, Subject: "owner", Action: "receipt." + req.Action, Server: op.Server, Operation: id, Result: op.Status, Code: 200})
	writeJSON(w, 200, op.Receipt)
}
