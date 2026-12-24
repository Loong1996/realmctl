package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/storage"
	"realmctl/internal/workflow"
)

func (s *Server) workList(w http.ResponseWriter, r *http.Request) {
	who := operator(r)
	q := r.URL.Query()
	rows := []workflow.Summary{}
	var pending int
	apps := map[string]string{}

	for _, row := range s.flows.List() {
		if !canReview(who, row) {
			continue
		}
		apps[row.App] = row.App
		if row.Status == "pending" {
			pending++
		}
		st := q.Get("status")
		if st != "" {
			switch st {
			case "running":
				if row.Status != "approved" && row.Status != "executing" && row.Status != "rolling_back" {
					continue
				}
			case "attention":
				if row.Status != "partial" && row.Status != "outcome_unknown" && row.Status != "rollback_failed" {
					continue
				}
			case "history":
				if row.Status == "pending" || row.Status == "approved" || row.Status == "executing" || row.Status == "rolling_back" {
					continue
				}
			default:
				if st != row.Status {
					continue
				}
			}
		}
		if id := q.Get("app_id"); id != "" && row.App != id {
			continue
		}
		if id := q.Get("server_id"); id != "" && !slices.Contains(row.Servers, id) {
			continue
		}
		if !strings.Contains(row.ID, q.Get("search")) {
			continue
		}
		day := row.Created.UTC().Format("2006-01-02")
		if day < q.Get("from") || q.Get("to") != "" && day > q.Get("to") {
			continue
		}
		rows = append(rows, row)
	}
	offset, _ := strconv.Atoi(q.Get("offset"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit < 1 {
		limit = 25
	}
	page := pageOf(rows, pageRequest{Offset: max(0, offset), Limit: min(100, limit)})
	reviewEnabled := pending > 0 || !who.admin() && who.Approve
	for id, a := range s.apps.Read().Apps {
		if !reviewEnabled && who.admin() && !a.Paused && a.ValidAt(time.Now()) {
			for _, g := range a.Grants {
				if g.Mode == integration.Request || slices.ContainsFunc(g.Policies, func(p integration.Policy) bool { return p.Mode == integration.Request }) {
					reviewEnabled = true
					break
				}
			}
		}
		if _, ok := apps[id]; ok {
			apps[id] = a.Name
		}
	}
	if _, ok := apps["local-management"]; ok {
		apps["local-management"] = "独立管理面板"
	}
	page["apps"] = apps
	page["pending"] = pending
	page["review_enabled"] = reviewEnabled
	writeJSON(w, 200, page)
}
func (s *Server) workDetail(w http.ResponseWriter, r *http.Request) {
	j, e := s.flows.Get(r.PathValue("id"))
	if e != nil || j.Compact || !canReview(operator(r), j.Summary) {
		writeErr(w, 404, "申请不存在或不可见")
		return
	}
	out := showJob(j, nil, true)
	_, out["authorized"] = s.principal(j)
	out["can_review"] = j.Status == "pending" && !(j.Source == "oauth" && j.Subject == operator(r).ID)
	out["can_reject"] = out["can_review"]
	if j.Status == "pending" && r.URL.Query().Get("verify") == "1" {
		_, bad := s.revalidate(r.Context(), j)
		if bad != nil {
			out["conflict"] = bad.Code
			out["can_review"] = false
		}
	}
	w.Header().Set("ETag", `"`+j.Revision+`"`)
	writeJSON(w, 200, out)
}

type reviewItem struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
}
type reviewInput struct {
	Items    []reviewItem `json:"items"`
	Decision string       `json:"decision"`
	Reason   string       `json:"reason"`
	Confirm  bool         `json:"confirm"`
	Actions  int          `json:"actions"`
	Paths    int          `json:"path_count"`
}

func (s *Server) workReview(w http.ResponseWriter, r *http.Request) {
	var in reviewInput
	if code := appBody(r, &in, 32768); code != 0 || !in.Confirm || len(in.Items) < 1 || len(in.Items) > 25 || in.Decision != "approve" && in.Decision != "reject" ||
		!workflow.ValidText(in.Reason, 240) || in.Decision == "reject" && in.Reason == "" {
		writeErr(w, 400, "请确认 1 至 25 项申请，拒绝时填写原因")
		return
	}
	who := operator(r)
	userVersion := subjectVersion(s.Engine.Store.Snapshot(), who.ID)
	jobs := []workflow.Job{}
	seen := map[string]bool{}
	actions, paths := 0, 0
	for _, item := range in.Items {
		j, e := s.flows.Get(item.ID)
		if e != nil || seen[j.ID] || !canReview(who, j.Summary) || j.Source == "oauth" && j.Subject == who.ID {
			writeErr(w, 403, "没有完整审批权限或属于本人委托")
			return
		}
		if j.Revision != item.Revision || j.Status != "pending" {
			writeErr(w, 409, "申请已改变或已处理，请刷新后再操作")
			return
		}
		seen[j.ID] = true
		actions += j.Actions
		paths += j.PathCount
		jobs = append(jobs, j)
	}
	if actions != in.Actions || paths != in.Paths {
		writeErr(w, 409, "确认的规则或线路变更数量不匹配")
		return
	}
	results := []any{}
	for _, j := range jobs {
		next, why := "rejected", ""
		if in.Decision == "approve" {
			next = "approved"
			if _, bad := s.revalidate(r.Context(), j); bad != nil {
				if bad.Status >= 500 || bad.Status == 429 {
					results = append(results, map[string]any{"id": j.ID, "error": bad.Code})
					continue
				}
				next, why = "conflict", bad.Code
			}
		}
		if userVersion == "" || userVersion != subjectVersion(s.Engine.Store.Snapshot(), who.ID) {
			writeErr(w, 403, "审批账号发生变化")
			return
		}
		now := time.Now().UTC()
		saved, err := s.flows.Change(j.ID, j.Revision, now, func(q *workflow.Job) error {
			if q.Status != "pending" {
				return workflow.ErrStage
			}
			q.Status, q.Reason, q.Actor, q.Note, q.Decided, q.ReviewerVersion = next, why, who.ID, in.Reason, &now, userVersion
			return nil
		})
		if err != nil {
			results = append(results, map[string]any{"id": j.ID, "error": err.Error()})
			continue
		}
		s.jobEvent(saved)
		results = append(results, saved.Summary)
	}
	writeJSON(w, 200, map[string]any{"items": results})
	s.wakeJobs()
}
func (s *Server) resources(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可管理容量")
		return
	}
	switch r.URL.Path {
	case "/api/work/export":
		w.Header().Set("Content-Disposition", `attachment; filename="realmctl-history.jsonl"`)
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		for _, row := range s.flows.List() {
			j, e := s.flows.Get(row.ID)
			if e == nil && !j.Active() && !j.Recoverable() && !j.Compact {
				if enc.Encode(showJob(j, nil, true)) != nil {
					return
				}
			}
		}
		return
	case "/api/work/cleanup":
		var in struct {
			History bool `json:"history"`
			Confirm bool `json:"confirm"`
		}
		if appBody(r, &in, 2048) != 0 || !in.Confirm {
			writeErr(w, 400, "请确认清理范围")
			return
		}
		stats, e := s.cleanup(time.Now().UTC(), in.History)
		if e != nil {
			writeErr(w, flowCode(e), e.Error())
			return
		}
		_ = s.apps.Record(integration.Audit{Subject: "owner", Action: "work.cleanup", Code: 200})
		writeJSON(w, 200, stats)
		return
	case "/api/work/limits":
		var l workflow.Limits
		if appBody(r, &l, 8192) != 0 || !l.Valid() {
			writeErr(w, 400, "容量或检测参数不在允许范围")
			return
		}
		if err := s.flows.SetLimits(l, expected(r)); err != nil {
			writeErr(w, flowCode(err), err.Error())
			return
		}
		_ = s.apps.Record(integration.Audit{Subject: "owner", Action: "work.limits", Code: 200})
	}
	l := s.flows.Limits()
	usage := s.flows.Usage(time.Now().UTC(), "", "")
	attention := 0
	for _, op := range s.apps.Read().Operations {
		if uncertain(op) {
			attention++
		}
	}
	s.writes.mu.Lock()
	submissions := s.writes.active
	s.writes.mu.Unlock()
	c := s.flows.Read()
	writeJSON(w, 200, map[string]any{
		"limits": l, "revision": workflow.Hash(l), "usage": usage,
		"direct_unresolved": attention, "submitting": submissions, "calls": s.writes.stats(),
		"storage": storage.Inspect(s.Engine.DataDir), "paths": len(c.Paths), "bindings": len(c.Owners),
		"health": s.routeHealth.stats(), "store_ok": s.flows.Err() == nil,
	})
}
