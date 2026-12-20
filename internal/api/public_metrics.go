package api

import (
	"realmctl/internal/integration"
	"realmctl/internal/meter"
	"realmctl/internal/model"
)

// Project metrics explicitly. The private snapshot also contains host names,
// interface names and error text that must never follow a metrics grant.
func projectFlow(f meter.Flow) map[string]any {
	out := map[string]any{"available": f.Available}
	if f.Available || f.Total.RX > 0 || f.Total.TX > 0 {
		out["rx_bytes"], out["tx_bytes"] = f.Total.RX, f.Total.TX
	}
	if f.Available {
		out["rx_bytes_per_second"], out["tx_bytes_per_second"] = f.RXSpeed, f.TXSpeed
	}
	return out
}
func allRulesVisible(p integration.Principal, g integration.Grant, n NodeSummary) bool {
	if !g.Has("rules:read") || len(g.Rules) > 0 || g.OwnOnly || len(g.Policies) > 0 || len(g.Paths) > 0 {
		return false
	}
	for _, r := range n.Rules {
		if !g.Sees(r.ID) || !bound(p.Entry, g, r) {
			return false
		}
	}
	return true
}
func visibleQuota(q meter.Usage, g integration.Grant, rules []model.Rule) bool {
	if q.Scope == "server" {
		return true
	}
	if q.Scope == "target" && !g.Has("targets:read") {
		return false
	}
	for _, rule := range rules {
		if q.Matches(rule) {
			return true
		}
	}
	return false
}
func projectMetrics(p integration.Principal, g integration.Grant, n NodeSummary) map[string]any {
	out := projectFlow(n.Live.Host)
	if len(g.Rules) > 0 || g.OwnOnly || len(g.Policies) > 0 || len(g.Paths) > 0 || g.Has("rules:read") && !allRulesVisible(p, g, n) {
		out = map[string]any{"available": false}
	}
	out["server_id"] = g.Server
	if n.Live.At != "" {
		out["at"] = n.Live.At
	}
	if !g.Has("rules:read") {
		return out
	}
	rules := []map[string]any{}
	for _, r := range n.Rules {
		if !g.Sees(r.ID) || !bound(p.Entry, g, r) {
			continue
		}
		stat, exists := n.Live.Rules[r.ID]
		if !exists {
			continue
		}
		row := projectFlow(stat.Flow)
		row["rule_id"], row["listen"], row["tcp_connections"] = r.ID, stat.Listen, stat.TCP
		if stat.UDP != nil {
			row["udp_flows"] = *stat.UDP
		}
		if n.SupportsTraffic {
			row["upstream"] = projectFlow(stat.Upstream)
			row["combined"] = projectFlow(stat.Combined)
			row["upstream_shared"] = stat.Shared
			row["quota_paused"] = stat.Paused
		}
		rules = append(rules, row)
	}
	out["rules"] = rules
	if !n.SupportsTraffic || !allRulesVisible(p, g, n) {
		return out
	}
	out["forwarding"] = map[string]any{"client": projectFlow(n.Live.Sides.Client), "upstream": projectFlow(n.Live.Sides.Upstream), "combined": projectFlow(n.Live.Sides.Combined)}
	if g.Has("alerts:read") {
		quotas := []meter.Usage{}
		for _, q := range n.Live.Quotas {
			if visibleQuota(q, g, n.Rules) {
				quotas = append(quotas, q)
			}
		}
		out["quotas"] = quotas
	}
	return out
}
func quotaAlert(n fleetNode, g integration.Grant, p integration.Principal) string {
	if !g.Has("alerts:read") || !g.Has("rules:read") {
		return ""
	}
	for _, r := range n.Rules {
		if n.Live.Rules[r.ID].Paused && g.Sees(r.ID) && bound(p.Entry, g, r) {
			return "quota_exceeded"
		}
	}
	if !allRulesVisible(p, g, n.NodeSummary) {
		return ""
	}
	code := ""
	for _, q := range n.Live.Quotas {
		if !visibleQuota(q, g, n.Rules) {
			continue
		}
		switch q.Status {
		case "exceeded":
			return "quota_exceeded"
		case "warning":
			code = "quota_warning"
		}
	}
	return code
}

// A warn-only quota may be over its limit without suspending anything.
// Preserve that distinction independently from the server's top alert.
func quotaSignal(n fleetNode, g integration.Grant, p integration.Principal) string {
	if !n.Online || !g.Has("alerts:read") || !g.Has("rules:read") {
		return ""
	}
	for _, r := range n.Rules {
		if n.Live.Rules[r.ID].Paused && g.Sees(r.ID) && bound(p.Entry, g, r) {
			return "paused"
		}
	}
	if !allRulesVisible(p, g, n.NodeSummary) {
		return ""
	}
	status := ""
	for _, q := range n.Live.Quotas {
		if !visibleQuota(q, g, n.Rules) {
			continue
		}
		if q.Paused {
			return "paused"
		}
		if q.Status == "warning" || q.Status == "exceeded" {
			status = "warning"
		}
	}
	return status
}
