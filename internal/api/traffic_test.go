package api

import (
	"bytes"
	"strings"
	"testing"

	"realmctl/internal/meter"
	"realmctl/internal/model"
)

func TestRemoteTrafficRolesAndRevisions(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	ab := a.pair(b.issue("manage"), "office")
	cb := c.pair(b.issue("read"), "office")
	a.send("POST", ab+"/targets", ports(), "", 200)
	var policy struct {
		Revision string              `json:"revision"`
		Metering bool                `json:"metering"`
		Policy   model.TrafficPolicy `json:"policy"`
	}
	a.getResult(a.send("GET", ab+"/traffic", nil, "", 200), &policy)
	if policy.Revision == "" || policy.Policy.Quotas == nil {
		t.Fatal(policy)
	}
	policy.Policy.Quotas = []model.Quota{{Scope: "server", Side: "host", Direction: "both", Action: "warn", ResetDay: 20, Warn: 80, Bytes: 500}}
	c.send("GET", cb+"/usage/target/10.0.1.10/client", nil, "", 200)
	c.send("PUT", cb+"/traffic", policy, policy.Revision, 403)
	a.send("PUT", ab+"/traffic", policy, policy.Revision, 200)
	a.send("PUT", ab+"/traffic", policy, policy.Revision, 412)
	b.getResult(b.send("GET", "/api/traffic", nil, "", 200), &policy)
	if len(policy.Policy.Quotas) != 1 {
		t.Fatal(policy)
	}
	if raw := b.send("GET", "/api/config", nil, "", 200); bytes.Contains(raw, []byte("quotas")) {
		t.Fatal("machine policy exported")
	}
	for _, path := range []string{"/usage/server/all/host", "/usage/target/10.0.1.10/upstream", "/usage/port/1443/combined"} {
		a.send("GET", ab+path, nil, "", 200)
	}
	a.send("GET", ab+"/usage/target/no.example/client", nil, "", 404)
	a.send("GET", ab+"/usage/port/1443/host", nil, "", 400)
	policy.Policy.Backend = "iptables"
	a.send("PUT", ab+"/traffic", policy, policy.Revision, 403)
	policy.Policy.Backend = "auto"
	policy.Policy.Interfaces = []string{"eth0"}
	a.send("PUT", ab+"/traffic", policy, "", 403)
	policy.Policy.Interfaces = nil
	policy.Metering = true
	a.send("PUT", ab+"/traffic", policy, policy.Revision, 403)
	policy.Metering = false
	policy.Revision = ""
	b.send("PUT", "/api/traffic", policy, "", 428)
	b.send("PUT", "/api/traffic", map[string]any{"policy": map[string]any{"backend": "nft"}, "metering": false}, "", 400)
	if len(b.api.Engine.Store.Snapshot().Traffic.Quotas) != 1 {
		t.Fatal("lost settings after invalid request")
	}
}

func TestOwnerOnlyDependencyActions(t *testing.T) {
	a, b := newNode(t), newNode(t)
	b.start()
	ab := a.pair(b.issue("manage"), "edge")
	a.send("GET", ab+"/doctor", nil, "", 404)
	a.send("POST", ab+"/doctor/install", map[string]bool{"confirm": true}, "", 404)
	a.send("GET", "/api/doctor", nil, "", 200)
	a.send("POST", "/api/doctor/install", map[string]any{"plan": "fake", "confirm": true, "package": "evil"}, "", 400)
	a.send("POST", "/api/doctor/install", map[string]any{"plan": "fake", "confirm": true}, "", 409)
	a.send("POST", "/api/ssh/jobs", map[string]any{"deps": true, "hosts": []string{"lab"}, "role": "read", "install": false}, "", 400)
	var user struct{ Key string }
	a.getResult(a.send("POST", "/api/users", map[string]any{"name": "ops", "role": "admin", "servers": []string{}}, "", 200), &user)
	a.token = user.Key
	a.send("GET", "/api/doctor", nil, "", 403)
	a.send("GET", "/api/doctor/job", nil, "", 403)
	a.send("POST", "/api/doctor/install", map[string]any{"plan": "fake", "confirm": true}, "", 403)
}

func TestQuotaAlertTransitions(t *testing.T) {
	b := newBook(t.TempDir())
	n := fleetNode{ID: "local", Name: "test", Online: true, NodeSummary: NodeSummary{Sync: "ready", Rules: []model.Rule{{ID: "x", Enabled: true}}}}
	n.Live.Rules = map[string]meter.Rule{"x": {Paused: true, Listen: "paused"}}
	n.Live.Quotas = []meter.Usage{{Quota: model.Quota{Scope: "port", Ref: "1443", Warn: 80, Side: "client", Direction: "rx"}, Status: "warning"}}
	for i := 0; i < 3; i++ {
		b.observe([]fleetNode{n})
	}
	if len(b.Items) != 1 || b.Items[0].Level != "warning" {
		t.Fatal(b.Items)
	}
	n.Live.Quotas[0].Status = "exceeded"
	n.Live.Quotas[0].Paused = true
	b.observe([]fleetNode{n})
	again := newBook(strings.TrimSuffix(b.path, "/alerts.json"))
	again.observe([]fleetNode{n})
	if len(again.Items) != 2 || !strings.Contains(again.Items[1].Message, "超额") {
		t.Fatal(again.Items)
	}
	n.Live.Quotas = nil
	again.observe([]fleetNode{n})
	if len(again.Items) != 3 || again.Items[2].Level != "info" || len(again.Active) != 0 {
		t.Fatal(again.Items, again.Active)
	}
}

func TestStorageWarningAndRecovery(t *testing.T) {
	b := newBook(t.TempDir())
	n := fleetNode{ID: "local", Name: "office", Online: true, NodeSummary: NodeSummary{StorageWarning: "low disk", FirewallError: "test issue"}}
	for i := 0; i < 3; i++ {
		b.observe([]fleetNode{n})
	}
	if len(b.Items) != 2 || b.Items[0].Level != "warning" || b.Items[0].Message != "low disk" {
		t.Fatal(b.Items)
	}
	n.StorageWarning = ""
	b.observe([]fleetNode{n})
	if len(b.Items) != 3 || b.Items[2].Level != "info" {
		t.Fatal(b.Items)
	}
}

func TestUnpairClearsOnlyActiveIssuesForRemovedServer(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	c.start()
	ab := a.pair(b.issue("manage"), "B")
	ac := a.pair(c.issue("read"), "C")
	bid := strings.TrimPrefix(ab, "/api/peers/servers/")
	cid := strings.TrimPrefix(ac, "/api/peers/servers/")
	book := a.api.alarms
	book.Active = map[string]string{bid: "down", bid + "/quota/port/80/client/both": "quota", bid + "/storage": "disk", cid + "/storage": "other", "local": "local health"}
	book.Items = []Alert{{ID: "kept", Server: bid, Message: "history"}}
	a.send("DELETE", ab, nil, "", 200)
	for _, got := range []*alarmBook{book, newBook(a.api.Engine.DataDir)} {
		if len(got.Active) != 2 || got.Active["local"] == "" || got.Active[cid+"/storage"] == "" || len(got.Items) != 1 || got.Items[0].ID != "kept" {
			t.Fatal(got.Active, got.Items)
		}
	}
}
