package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
	"realmctl/internal/storage"
	"realmctl/internal/store"
	"realmctl/internal/workflow"
)

var configTag = regexp.MustCompile(`^[a-f0-9]{64}$`)

type ruleTransaction struct {
	ID      string        `json:"operation_id"`
	Batch   ops.RuleEdits `json:"batch"`
	Preview bool          `json:"preview"`
}

func receiptOf(st model.State, id, controller string) (model.RuleReceipt, bool) {
	now := time.Now().Unix()
	for _, v := range st.APIReceipts {
		if v.ID == id && v.Controller == controller && v.Expires > now {
			return v, true
		}
	}
	return model.RuleReceipt{}, false
}

func (s *Server) receiptOnPeer(w http.ResponseWriter, r *http.Request) {
	caller, ok := peers.Caller(r.Context())
	if !ok || caller.Role != "manage" {
		writeErr(w, 403, "未获授权")
		return
	}
	v, ok := receiptOf(s.Engine.Store.Snapshot(), r.PathValue("id"), caller.ID)
	if !ok {
		writeErr(w, 404, "没有此操作")
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) commitOnPeer(w http.ResponseWriter, r *http.Request) {
	caller, ok := peers.Caller(r.Context())
	if !ok || caller.Role != "manage" {
		writeErr(w, 403, "未获授权")
		return
	}
	var tx ruleTransaction
	if readTargetBody(w, r, &tx) != nil {
		writeErr(w, 400, "操作格式无效")
		return
	}
	v, status := s.commitRules(r.Context(), tx, expected(r), attribution(r, "应用修改转发"))
	if status != 200 {
		writeErr(w, status, http.StatusText(status))
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) commitRules(ctx context.Context, tx ruleTransaction, version string, by model.Change) (model.RuleReceipt, int) {
	var result model.RuleReceipt
	if !integration.ObjectID.MatchString(tx.ID) || !configTag.MatchString(version) || !tx.Batch.Valid() {
		return result, 400
	}
	actor, remote := peers.Caller(ctx)
	controller := "local"
	if remote {
		controller = actor.ID
	}
	encoded, _ := json.Marshal(tx.Batch)
	digest := integration.Digest(version + string(encoded))
	var replay = errors.New("existing operation")
	validate := func(st *model.State) error {
		if remote {
			allowed := false
			for _, c := range st.Controllers {
				if c == actor && c.Role == "manage" && (c.Reverse || st.Settings.PeerListen != "") {
					allowed = true
					break
				}
			}
			if !allowed {
				return integration.ErrGrant
			}
		}
		if old, ok := receiptOf(*st, tx.ID, controller); ok {
			if old.RequestHash != digest {
				return ops.ErrConflict
			}
			result = old
			return replay
		}
		for _, e := range tx.Batch.Changes {
			if !s.metrics.CanGrow() && (e.Action == "create" || e.Action == "update" || e.Action == "enable") {
				return workflow.ErrDisk
			}
		}
		if free, ok := storage.Free(s.Engine.DataDir); ok && free < storage.ReserveBytes+uint64(len(encoded)) {
			return workflow.ErrDisk
		}
		next, ids, count, err := ops.ApplyRuleEdits(*st, tx.Batch, version)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		result = model.RuleReceipt{ID: tx.ID, Controller: controller, RequestHash: digest, Rules: ids, Count: count, Status: "outcome_unknown", Revision: ops.ConfigRevision(next), Expires: now.Add(integration.Retention).Unix()}
		if tx.Preview {
			return nil
		}
		if count == 0 {
			result.Status = "unchanged"
		} else {
			next.Change = by
		}
		keep := next.APIReceipts[:0]
		for _, prior := range next.APIReceipts {
			if prior.Expires > now.Unix() {
				keep = append(keep, prior)
			}
		}
		if len(keep) >= integration.MaxOperations {
			return integration.ErrLimit
		}
		next.APIReceipts = append(keep, result)
		*st = next
		return nil
	}
	if ctx.Err() != nil {
		return result, 503
	}
	var err error
	if tx.Preview {
		st := s.Engine.Store.Snapshot()
		err = validate(&st)
	} else {
		err = s.Engine.Store.Update(validate)
	}
	switch {
	case errors.Is(err, replay):
		return result, 200
	case errors.Is(err, ops.ErrConflict):
		return result, 412
	case errors.Is(err, ops.ErrMissingRule):
		return result, 404
	case errors.Is(err, integration.ErrGrant):
		return result, 403
	case errors.Is(err, integration.ErrLimit):
		return result, 429
	case errors.Is(err, workflow.ErrDisk), errors.Is(err, store.ErrUnwritable):
		return result, 507
	case err != nil:
		return result, 400
	}
	if tx.Preview || result.Count == 0 {
		return result, 200
	}
	// The intent and configuration are already durable. A crash before the
	// second write leaves an explicit unknown outcome, never a second apply.
	sync := s.Engine.Sync(context.Background())
	result.Status = "applied"
	if sync.FirewallError != "" || sync.RealmError != "" {
		result.Status = "saved_with_errors"
	}
	if err = s.Engine.Store.Update(func(st *model.State) error {
		for i, v := range st.APIReceipts {
			if v.ID == result.ID && v.Controller == controller {
				st.APIReceipts[i] = result
				return nil
			}
		}
		return ops.ErrMissingRule
	}); err != nil {
		return result, 502
	}
	return result, 200
}
