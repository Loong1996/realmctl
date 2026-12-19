package api

import (
	"context"
	"net/http"
	"realmctl/internal/engine"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
	"realmctl/internal/store"
)

func attribution(r *http.Request, action string) model.Change {
	by := peers.Operator(r.Context())
	if caller, ok := peers.Caller(r.Context()); ok {
		machine := caller.Name + " · " + caller.ID[:12]
		if by != "" {
			by = machine + " / " + by
		} else {
			by = machine
		}
	}
	if by == "" {
		by = "本机管理员"
	}
	return model.Change{By: by, Action: action}
}
func (s *Server) exportConfig(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"revision": ops.ConfigRevision(st), "document": model.Export(st)})
}
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	rows := make([]model.VersionRecord, len(st.History))
	for i, item := range st.History {
		rows[len(rows)-1-i] = item
	}
	writeJSON(w, 200, map[string]any{"revision": ops.ConfigRevision(st), "history": rows})
}
func (s *Server) readArchive(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	item, err := store.ReadArchive(s.Engine.Store.Dir(), st, r.PathValue("id"))
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, item)
}

type changeset struct {
	Revision string             `json:"revision,omitempty"`
	Changes  []model.Difference `json:"changes"`
	Preview  bool               `json:"preview"`
	Applied  bool               `json:"applied"`
	engine.Result
}

func (s *Server) batch(w http.ResponseWriter, r *http.Request) {
	var b ops.Batch
	if err := readTargetBody(w, r, &b); err != nil {
		writeErr(w, 400, "请求无效。请核对备份格式和大小（上限 1 MiB）")
		return
	}
	rev := expected(r)
	if rev == "" {
		writeErr(w, http.StatusPreconditionRequired, "缺少配置版本，请刷新后重试")
		return
	}
	st := s.Engine.Store.Snapshot()
	if b.Action == "restore" {
		item, err := store.ReadArchive(s.Engine.Store.Dir(), st, b.HistoryID)
		if err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		b.Document = &item.Document
	}
	if b.Preview {
		_, diff, err := ops.Prepare(st, b, rev)
		if err != nil {
			writeChangeError(w, err)
			return
		}
		writeJSON(w, 200, changeset{Changes: diff, Preview: true})
		return
	}
	var result changeset
	err := s.Engine.Store.Update(func(current *model.State) error {
		next, diff, err := ops.Prepare(*current, b, rev)
		if err != nil {
			return err
		}
		result.Changes = diff
		result.Revision = ops.ConfigRevision(next)
		if len(diff) > 0 {
			next.Change = attribution(r, b.Label())
			*current = next
		}
		return nil
	})
	if err != nil {
		writeChangeError(w, err)
		return
	}
	if len(result.Changes) > 0 {
		result.Result = s.Engine.Sync(context.Background())
		result.Applied = result.RealmError == "" && result.FirewallError == ""
	}
	writeJSON(w, 200, result)
}
