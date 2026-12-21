package api

import (
	"errors"
	"net/http"
	"slices"

	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
)

func (s *Server) trafficSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == "PUT" {
		var input struct {
			Revision string               `json:"revision"`
			Metering *bool                `json:"metering"`
			Policy   *model.TrafficPolicy `json:"policy"`
		}
		if readTargetBody(w, r, &input) != nil || input.Metering == nil || input.Policy == nil || input.Policy.Quotas == nil {
			writeErr(w, 400, "请提交完整的计量与配额设置")
			return
		}
		want := expected(r)
		if want == "" {
			want = input.Revision
		}
		if want == "" {
			writeErr(w, 428, "缺少配置版本，请刷新后重试")
			return
		}
		_, remote := peers.Caller(r.Context())
		privileged := !remote && operator(r).admin()
		denied := errors.New("计量方式、网卡和开关只能由该服务器的本机管理员修改")
		err := s.Engine.Store.Update(func(st *model.State) error {
			before := st.TrafficConfig()
			after := *input.Policy
			if !privileged && (*input.Metering != st.Settings.Metering || after.Backend != before.Backend ||
				after.ExcludeVirtual != before.ExcludeVirtual || !slices.Equal(after.Interfaces, before.Interfaces)) {
				return denied
			}
			if err := ops.SetTraffic(st, after, *input.Metering, want); err != nil {
				return err
			}
			by := attribution(r, "更新流量计量与配额")
			model.AddEvent(st, "info", by.By+" · "+by.Action)
			return nil
		})
		if errors.Is(err, denied) {
			writeErr(w, 403, err.Error())
			return
		}
		if err != nil {
			writeChangeError(w, err)
			return
		}
		s.Engine.SampleTraffic(r.Context())
		s.alarms.observe([]fleetNode{{ID: "local", Name: peers.LocalLabel(s.Engine.Store.Snapshot().LocalName), Online: true, NodeSummary: s.summary("admin")}})
	}
	st := s.Engine.Store.Snapshot()
	cfg := st.TrafficConfig()
	rev := ops.TrafficRevision(st)
	w.Header().Set("ETag", `"`+rev+`"`)
	writeJSON(w, 200, map[string]any{"revision": rev, "metering": st.Settings.Metering, "policy": cfg, "interfaces": meter.Interfaces(cfg), "live": s.metrics.Snapshot()})
}
func (s *Server) usageHistory(w http.ResponseWriter, r *http.Request) {
	scope, ref, side := r.PathValue("scope"), r.PathValue("ref"), r.PathValue("side")
	if scope == "server" && ref != "all" || scope != "server" && scope != "target" && scope != "port" && scope != "rule" ||
		side != "client" && side != "upstream" && side != "combined" && !(scope == "server" && side == "host") {
		writeErr(w, 400, "统计范围无效")
		return
	}
	if scope != "server" {
		visible := false
		for _, rule := range s.Engine.Store.Snapshot().Rules {
			if scope == "rule" && rule.ID == ref || (meter.Usage{Quota: model.Quota{Scope: scope, Ref: ref}}).Matches(rule) {
				visible = true
				break
			}
		}
		if !visible {
			writeErr(w, 404, "规则或目标已移除")
			return
		}
	}
	writeJSON(w, 200, s.metrics.Series(scope, ref, side))
}
