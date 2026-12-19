package api

import (
	"encoding/json"
	"strings"
	"testing"

	"realmctl/internal/integration"
	"realmctl/internal/meter"
	"realmctl/internal/model"
)

func TestScopedQuotaAndCounters(t *testing.T) {
	visible := model.Rule{ID: "first", Enabled: true, ListenPort: 80, RemoteHost: "private.example"}
	hidden := model.Rule{ID: "second", Enabled: true, ListenPort: 81, RemoteHost: "hidden.example"}
	f := meter.Flow{Available: true, Total: meter.Bytes{RX: 210, TX: 120}}
	n := fleetNode{Online: true, NodeSummary: NodeSummary{SupportsTraffic: true, Sync: "1", RealmRunning: true,
		Rules: []model.Rule{visible, hidden},
		Live: meter.Live{Host: f, Rules: map[string]meter.Rule{
			"first":  {Flow: f, Upstream: f, Combined: f, Paused: true, Listen: "paused"},
			"second": {Flow: f, Listen: "ready"},
		}, Interfaces: []meter.Interface{{Name: "secret-interface"}}, Quotas: []meter.Usage{
			{Quota: model.Quota{Scope: "server", Side: "host"}, Status: "warning"},
			{Quota: model.Quota{Scope: "target", Ref: "private.example"}, Status: "exceeded"},
			{Quota: model.Quota{Scope: "port", Ref: "81"}, Status: "ok"},
			{Quota: model.Quota{Scope: "port", Ref: "9999"}, Status: "ok"},
		}},
	}}
	g := integration.Grant{Server: "local", Scopes: []string{"metrics:read", "alerts:read", "rules:read"}, Rules: []string{"first"}}
	p := integration.Principal{Entry: integration.Entry{Bindings: map[string]string{"local/first": binding(visible, false)}}}
	p.Grants = []integration.Grant{g}
	output := func(m map[string]any) string {
		raw, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	s := output(projectMetrics(p, g, n.NodeSummary))
	for _, sensitive := range []string{"secret-interface", `"rule_id":"second"`, "hidden.example", "private.example", "quotas", "forwarding"} {
		if strings.Contains(s, sensitive) {
			t.Fatal(sensitive, s)
		}
	}
	if !strings.Contains(s, `"quota_paused":true`) || !strings.Contains(s, `"rx_bytes":210`) || !strings.Contains(s, `"upstream"`) || alertKind(n, g, p) != "quota_exceeded" {
		t.Fatal(s)
	}
	n.Rules[0].RemoteHost = "changed.example"
	if s = output(projectMetrics(p, g, n.NodeSummary)); strings.Contains(s, "first") || alertKind(n, g, p) != "" {
		t.Fatal(s)
	}
	n.Rules[0] = visible
	n.Live.Rules["first"] = meter.Rule{Flow: f, Listen: "ready"}
	g.Rules = nil
	p.Entry = integration.Entry{}
	m := projectMetrics(p, g, n.NodeSummary)
	if s = output(m); strings.Contains(s, "private.example") || strings.Contains(s, "9999") || !strings.Contains(s, "forwarding") || len(m["quotas"].([]meter.Usage)) != 2 || alertKind(n, g, p) != "quota_warning" {
		t.Fatal(s, alertKind(n, g, p))
	}
	g.Scopes = append(g.Scopes, "targets:read")
	if s = output(projectMetrics(p, g, n.NodeSummary)); !strings.Contains(s, "private.example") || alertKind(n, g, p) != "quota_exceeded" {
		t.Fatal(s)
	}
	g.Scopes = []string{"metrics:read"}
	if s = output(projectMetrics(p, g, n.NodeSummary)); strings.Contains(s, "rules") || strings.Contains(s, "quotas") || strings.Contains(s, "private") {
		t.Fatal(s)
	}
}
