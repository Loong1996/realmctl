package api

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

func TestPanelServerAddressPath(t *testing.T) {
	hub, relay := newNode(t), newNode(t)
	setEntry := func(n *node, addr string) {
		t.Helper()
		if err := n.api.Engine.Store.Update(func(st *model.State) error { st.SetEntryHost(addr); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	setEntry(hub, "hk.example.org")
	setEntry(relay, "10.22.0.5")
	relay.start()
	id := strings.TrimPrefix(hub.pair(relay.issue("manage"), "香港中转"), "/api/peers/servers/")
	client := owner(hub)
	path := hopPath("local", id, "simple", 22340, 22340)
	path.Spec.Client = serverAddressID
	path.Spec.Hops[1].Address = serverAddressID
	in := workflow.Intent{Paths: []workflow.PathEdit{path}}
	app := newClient(hub, fullGrant("local"), fullGrant(id))
	planned(t, app, "paths", in, 200)
	readOnly := newClient(hub, integration.Grant{Server: "local", Scopes: []string{"servers:read", "paths:read"}}, integration.Grant{Server: id, Scopes: []string{"servers:read", "paths:read"}})
	planned(t, readOnly, "paths", in, 403)
	var delegate struct{ Key string }
	hub.getResult(hub.send("POST", "/api/users", map[string]any{"name": "额外管理员", "role": "admin"}, "", 200), &delegate)
	apiClient{n: hub, key: delegate.Key}.request("POST", "/api/work/preview", in, "", "", 200)
	preview := func() ticket {
		t.Helper()
		result := client.request("POST", "/api/work/preview", in, "", "", 200)
		var v ticket
		hub.getResult(result.Body.Bytes(), &v)
		if v.Actions != 2 || v.Preview == "" {
			t.Fatal("bad preview", v)
		}
		return v
	}
	apply := func(v ticket, status int) ticket {
		t.Helper()
		res := client.request("POST", "/api/work/execute", in, `"`+v.Preview+`"`, integration.Random(12), status, v.Preview)
		var j ticket
		if status >= 400 {
			return j
		}
		hub.getResult(res.Body.Bytes(), &j)
		return j
	}
	loop := hopPath("local", id, "loop", 22341, 22341)
	loop.Spec.Client = serverAddressID
	loop.Spec.Hops[1].Address = serverAddressID
	loop.Spec.Host, loop.Spec.Port = "10.22.0.5", 22341
	denied := client.request("POST", "/api/work/preview", workflow.Intent{Paths: []workflow.PathEdit{loop}}, "", "", 409)
	if !strings.Contains(denied.Body.String(), "routing_loop") {
		t.Fatal("wrong failure", denied.Body.String())
	}
	first := preview()
	if len(hub.api.flows.Read().Profiles) != 0 || len(hub.api.Engine.Store.Snapshot().Rules) != 0 || len(relay.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("preview mutated state")
	}
	setEntry(relay, "10.22.0.6")
	apply(first, 412)
	j := execute(t, hub, apply(preview(), 202).ID, "start", "success")
	c := hub.api.flows.Read()
	p := c.Paths[j.Paths[0]]
	if len(c.Profiles) != 0 || len(c.PanelChecks) != 0 || p.ClientHost != "hk.example.org" || p.ClientPort != 22340 || p.Hops[0].Host != "10.22.0.6" || p.Hops[0].Remote != 22340 || p.Hops[1].Host != "192.0.2.6" {
		t.Fatal("wrong path", p)
	}
	planned(t, readOnly, "paths", in, 403)
	measure := func() workflow.Sample {
		return hub.api.measureWith(context.Background(), c, p, time.Second, func(ctx context.Context, id string) (NodeSummary, model.LinkedServer, int) {
			node, link, status := hub.api.loadNode(ctx, id)
			node.Sync = "now"
			node.RealmRunning = true
			node.Live.Rules = map[string]meter.Rule{}
			for _, r := range node.Rules {
				node.Live.Rules[r.ID] = meter.Rule{Listen: "ready"}
			}
			return node, link, status
		})
	}
	if sample := measure(); sample.State != "unverified" || len(sample.Hops) != 2 {
		t.Fatal("missing probe consent", sample)
	}
	setEntry(relay, "10.22.0.7")
	if sample := measure(); sample.State != "drift" {
		t.Fatal("missing address drift", sample)
	}
	setEntry(relay, "10.22.0.6")
	in.Paths = []workflow.PathEdit{{Action: "delete", ID: p.ID}}
	execute(t, hub, apply(preview(), 202).ID, "start", "success")
	if len(hub.api.Engine.Store.Snapshot().Rules) != 0 || len(relay.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("delete left rules")
	}
}

func TestPanelHealthDoesNotRegisterOrExpandAccess(t *testing.T) {
	n := newNode(t)
	c := owner(n)
	const path = "/api/work/profiles/local/checks"
	toggle := func(enabled bool, want int) {
		p, _ := panelProfile(n.api.flows.Read(), "local")
		c.request("PUT", path, map[string]bool{"enabled": enabled}, `"`+workflow.Hash(p)+`"`, "", want)
	}
	toggle(true, 200)
	reopened := workflow.Open(n.api.Engine.DataDir)
	if reopened.Err() != nil || !reopened.Read().PanelChecks["local"] {
		t.Fatal("missing probe settings after restart", reopened.Err())
	}
	if p, registered := panelProfile(n.api.flows.Read(), "local"); registered || !p.ProbeEntry || !p.ProbeTargets {
		t.Fatal(p, registered)
	}
	c.request("PUT", path, map[string]bool{"enabled": false}, `"`+workflow.Hash(workflow.Profile{})+`"`, "", 412)
	toggle(false, 200)
	toggle(true, 200)
	original := inventory("edge.example.com")
	original.AllowApps = false
	original.ProbeEntry = true
	appProfile(t, n, "local", original)
	if len(n.api.flows.Read().PanelChecks) > 0 {
		t.Fatal("registration did not supersede defaults")
	}
	toggle(true, 200)
	original.ProbeTargets = true
	if p, ok := panelProfile(n.api.flows.Read(), "local"); !ok || workflow.Hash(original) != workflow.Hash(p) {
		t.Fatal("other settings changed", p)
	}
	toggle(false, 200)
	if p, _ := panelProfile(n.api.flows.Read(), "local"); p.ProbeTargets || p.ProbeEntry || p.AllowApps {
		t.Fatal("unexpected grants")
	}
}

func TestPanelChecksUseOnlyCurrentBoundPath(t *testing.T) {
	n := newNode(t)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	rule := model.Rule{ID: "test", Enabled: true, TCP: true, ListenAddr: "127.0.0.1", ListenPort: port, RemoteHost: "127.0.0.1", RemotePort: port}
	if err := n.api.Engine.Store.Update(func(s *model.State) error { s.Rules = []model.Rule{rule}; return nil }); err != nil {
		t.Fatal(err)
	}
	path := workflow.Path{ID: integration.Random(16), App: "local-management", Enabled: true, TCP: true, ClientHost: "127.0.0.1", ClientAddress: serverAddressID, ClientPort: port,
		Hops: []workflow.Hop{{Server: "local", Port: port, Host: rule.RemoteHost, Remote: port, Rule: rule.ID, Fingerprint: workflow.Fingerprint(rule)}}}
	node := NodeSummary{Sync: "now", Role: "manage", EntryHost: "127.0.0.1", Rules: []model.Rule{rule}, RealmRunning: true, Live: meter.Live{Rules: map[string]meter.Rule{"test": {Listen: "ready"}}}}
	c := workflow.NewCatalog()
	measure := func() workflow.Sample {
		return n.api.measureWith(context.Background(), c, path, time.Second, func(context.Context, string) (NodeSummary, model.LinkedServer, int) {
			return node, model.LinkedServer{}, 200
		})
	}
	if state := measure(); state.State != "unverified" || state.Entry != "unverified" || state.Hops[0].Target != "unverified" {
		t.Fatal(state)
	}
	c.PanelChecks = map[string]bool{"local": true}
	if state := measure(); state.State != "up" || state.Entry != "ok" || state.Hops[0].Target != "ok" {
		t.Fatal(state)
	}
	node.EntryHost = "changed.example.org"
	if state := measure(); state.State != "drift" || state.Code != "entry_changed" {
		t.Fatal(state)
	}
	node.EntryHost = "127.0.0.1"
	path.App = "not-panel"
	if state := measure(); state.State != "unverified" || state.Entry != "unverified" || state.Hops[0].Target != "unverified" {
		t.Fatal("panel setting applied to other app", state)
	}
}
