package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"realmctl/internal/integration"
	"realmctl/internal/workflow"
)

type lab struct {
	hub, second, ix *node
	edgeID, relayID string
	client          apiClient
}

func newLab(t *testing.T, mode string) lab {
	t.Helper()
	a, b, ix := newNode(t), newNode(t), newNode(t)
	b.start()
	ix.start()
	eb := strings.TrimPrefix(a.pair(b.issue("manage"), "B"), "/api/peers/servers/")
	relay := strings.TrimPrefix(a.pair(ix.issue("manage"), "IX"), "/api/peers/servers/")
	for id, addr := range map[string]string{"local": "edge-a.example.org", eb: "edge-b.example.org", relay: "ix.example.org"} {
		p := inventory(addr)
		p.Targets = nil
		if id == relay {
			p.Ports = []integration.Range{{Start: 30000, End: 31000}}
		}
		appProfile(t, a, id, p)
	}
	g := scopedGrant(relay)
	g.Mode = mode
	c := newClient(a, scopedGrant("local"), scopedGrant(eb), g)
	return lab{a, b, ix, eb, relay, c}
}
func hopPath(edge, relay, ext string, port, transit int) workflow.PathEdit {
	on := true
	return workflow.PathEdit{Action: "create", Spec: &workflow.Spec{Name: "线路 " + ext, External: ext, Group: "HK", TCP: true, UDP: true, Enabled: &on, Client: "main",
		Hops: []workflow.Link{{Server: edge, Listen: "0.0.0.0", Port: port}, {Server: relay, Listen: "0.0.0.0", Port: transit, Address: "inside"}}, Host: "192.0.2.6", Port: 443}}
}
func (l lab) two() workflow.Intent {
	return workflow.Intent{Paths: []workflow.PathEdit{hopPath("local", l.relayID, "a", 20001, 30001), hopPath(l.edgeID, l.relayID, "b", 20001, 30001)}}
}
func execute(t *testing.T, n *node, id, mode, want string) workflow.Job {
	t.Helper()
	n.api.executeJob(context.Background(), id, mode)
	row, err := n.api.flows.Get(id)
	if err != nil || row.Status != want {
		t.Fatalf("got %s reason %s expected %s err %v steps %+v", row.Status, row.Reason, want, err, row.Plan.Steps)
	}
	return row
}
func order(t *testing.T, c apiClient, in workflow.Intent) workflow.Job {
	t.Helper()
	view := planned(t, c, "paths", in, 200)
	row := submitTicket(t, c, "paths", in, view, integration.Random(12), 202)
	return execute(t, c.n, row.ID, "start", "success")
}
func TestSharedRelayLifecycleAndMixedApproval(t *testing.T) {
	l := newLab(t, "request")
	in := l.two()
	v := planned(t, l.client, "paths", in, 200)
	if !v.Approval || v.Actions != 3 || v.Count != 2 {
		t.Fatal(v)
	}
	submitTicket(t, l.client, "paths", in, v, integration.Random(12), 403)
	key := integration.Random(12)
	ticket := submitTicket(t, l.client, "proposals", in, v, key, 202)
	for _, node := range []*node{l.hub, l.second, l.ix} {
		if len(node.api.Engine.Store.Snapshot().Rules) != 0 {
			t.Fatal("early write")
		}
	}
	o := owner(l.hub)
	o.request("POST", "/api/work/review", review(l.client, ticket), "", "", 200)
	job := execute(t, l.hub, ticket.ID, "start", "success")
	if job.Plan.Steps[0].Server != l.relayID {
		t.Fatal("upstream before relay")
	}
	for _, n := range []*node{l.hub, l.second} {
		r := n.api.Engine.Store.Snapshot().Rules
		if len(r) != 1 || r[0].RemoteHost != "10.0.0.15" || r[0].RemotePort != 30001 || r[0].ListenPort != 20001 {
			t.Fatal(r)
		}
	}
	cat := l.hub.api.flows.Read()
	if len(cat.Paths) != 2 || len(cat.Owners) != 3 || len(l.ix.api.Engine.Store.Snapshot().Rules) != 1 {
		t.Fatal(len(cat.Paths), len(cat.Owners))
	}
	relayRule := l.ix.api.Engine.Store.Snapshot().Rules[0].ID
	if len(cat.References(l.relayID, relayRule)) != 2 {
		t.Fatal("missing shared bindings")
	}
	if repr := l.client.get(v1Root+"/paths?limit=1", 200).Body.String(); !strings.Contains(repr, `"total":2`) || strings.Contains(repr, "fingerprint") {
		t.Fatal(repr)
	}
	l.client.get(v1Root+"/paths/"+job.Paths[0], 200)
	again := submitTicket(t, l.client, "proposals", in, v, key, 202)
	if again.ID != ticket.ID || again.Status != "success" {
		t.Fatal(again)
	}
	l.hub.api.flows = workflow.Open(l.hub.api.Engine.DataDir)
	for i, id := range job.Paths {
		remove := workflow.Intent{Paths: []workflow.PathEdit{{Action: "delete", ID: id}}}
		view := planned(t, l.client, "paths", remove, 200)
		if !view.Approval || view.Actions != i+1 {
			t.Fatal(view)
		}
		q := submitTicket(t, l.client, "proposals", remove, view, integration.Random(12), 202)
		o.request("POST", "/api/work/review", review(l.client, q), "", "", 200)
		execute(t, l.hub, q.ID, "start", "success")
		if len(l.ix.api.Engine.Store.Snapshot().Rules) != 1-i {
			t.Fatal("bad shared cleanup")
		}
	}
}
func TestPathDenyLoopsAndStalePreview(t *testing.T) {
	l := newLab(t, "direct")
	in := l.two()
	in.Paths[1].Spec.Host = "127.0.0.1"
	planned(t, l.client, "paths", in, 409)
	in.Paths[1].Spec.Hops[1].Port = 30009
	planned(t, l.client, "paths", in, 200)
	restricted := scopedGrant(l.relayID)
	restricted.Policies = []integration.Policy{{Mode: "direct"}, {Mode: "deny", Targets: []string{"127.0.0.1"}}}
	deniedClient := newClient(l.hub, scopedGrant("local"), scopedGrant(l.edgeID), restricted)
	planned(t, deniedClient, "paths", in, 403)
	in = l.two()
	in.Paths[1].Spec.Hops[1].Server = l.edgeID
	planned(t, l.client, "paths", in, 409)
	in = l.two()
	untrusted := newClient(l.hub, scopedGrant("local"))
	planned(t, untrusted, "paths", in, 403)
	view := planned(t, l.client, "paths", in, 200)
	l.ix.send("POST", "/api/rules", sampleEdit(30002), "", 200)
	submitTicket(t, l.client, "paths", in, view, integration.Random(12), 412)
	if len(l.hub.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("partial change")
	}
}

func TestAutoAllocateBatchAndProtectManualRule(t *testing.T) {
	n := newNode(t)
	p := inventory("edge.example.org")
	appProfile(t, n, "local", p)
	n.send("POST", "/api/rules", sampleEdit(20030), "", 200)
	r := n.api.Engine.Store.Snapshot().Rules[0]
	g := scopedGrant("local")
	g.Rules = []string{r.ID}
	g.MaxRules = 50
	c := newClient(n, g)
	disabled := false
	var in workflow.Intent
	for i := 0; i < 50; i++ {
		q := workflow.Spec{Name: "线路", External: fmt.Sprintf("port-%d", i), TCP: true, Enabled: &disabled, Host: r.RemoteHost, Port: r.RemotePort, Hops: []workflow.Link{{Server: "local", Listen: r.ListenAddr, Start: 20000, Step: 2}}}
		if i == 0 {
			q.Hops[0] = workflow.Link{Rule: r.ID, Server: "local", Listen: r.ListenAddr, Port: r.ListenPort}
		}
		in.Paths = append(in.Paths, workflow.PathEdit{Action: "create", Spec: &q})
	}
	j := order(t, c, in)
	if j.Actions != 49 || j.PathCount != 50 || len(n.api.Engine.Store.Snapshot().Rules) != 50 {
		t.Fatal(j.Actions)
	}
	for _, row := range n.api.Engine.Store.Snapshot().Rules {
		if row.ListenPort%2 != 0 || row.ListenPort == 20006 {
			t.Fatal(row)
		}
	}
	order(t, c, workflow.Intent{Paths: []workflow.PathEdit{{ID: j.Paths[0], Action: "delete"}}})
	if len(n.api.Engine.Store.Snapshot().Rules) != 50 {
		t.Fatal("deleted manual rule")
	}
}
func TestAuthorizationChangeBeforeWorker(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	g := scopedGrant("local")
	c := newClient(n, g)
	in := singleRequest(20080)
	j := submitTicket(t, c, "changes", in, planned(t, c, "changes", in, 200), integration.Random(16), 202)
	owner(n).request("POST", "/api/apps/"+c.id+"/pause", nil, "", "", 200)
	execute(t, n, j.ID, "start", "conflict")
	if len(n.api.Engine.Store.Snapshot().Rules) > 0 {
		t.Fatal("wrote after revoke")
	}
}

func TestRouteMigrationAndSafeDetach(t *testing.T) {
	l := newLab(t, "direct")
	p := inventory("ix.example.org")
	p.Targets = append(p.Targets, workflow.Target{Host: "192.0.2.7", Ports: []integration.Range{{Start: 443}}})
	appProfile(t, l.hub, l.relayID, p)
	first := order(t, l.client, l.two())
	// Moving a shared listener alone would change the other front's target.
	moved := l.two()
	for i := range moved.Paths {
		moved.Paths[i].ID = first.Paths[i]
		moved.Paths[i].Action = "update"
		moved.Paths[i].Spec.Host = "192.0.2.7"
	}
	planned(t, l.client, "paths", workflow.Intent{Paths: moved.Paths[:1]}, 409)
	// All references change together, producing a single IX action.
	result := order(t, l.client, moved)
	if len(result.Plan.Impact) != 2 || result.Actions != 1 {
		t.Fatal(result.Actions, result.Plan.Impact)
	}
	if l.ix.api.Engine.Store.Snapshot().Rules[0].RemoteHost != "192.0.2.7" {
		t.Fatal("destination not updated")
	}
	moved.Paths = moved.Paths[:1]
	moved.Paths[0].Spec.Hops[1].Port = 30007
	moved.Paths[0].Spec.Client = "nat"
	split := order(t, l.client, moved)
	cat := l.hub.api.flows.Read()
	if split.Actions != 2 || len(l.ix.api.Engine.Store.Snapshot().Rules) != 2 || cat.Paths[first.Paths[0]].ClientPort != 41001 {
		t.Fatal("migration failed")
	}
	if l.second.api.Engine.Store.Snapshot().Rules[0].RemotePort != 30001 {
		t.Fatal("affected unrelated front")
	}
	detached := order(t, l.client, workflow.Intent{Paths: []workflow.PathEdit{{ID: first.Paths[0], Action: "detach"}}})
	if detached.Actions != 0 || len(l.ix.api.Engine.Store.Snapshot().Rules) != 2 || len(l.hub.api.flows.Read().Paths) != 1 {
		t.Fatal("detach removed a real rule")
	}
}

func TestSwitchBeforeRemovingOriginalRelayPort(t *testing.T) {
	l := newLab(t, "direct")
	in := workflow.Intent{Paths: []workflow.PathEdit{hopPath("local", l.relayID, "one", 21067, 30021)}}
	first := order(t, l.client, in)
	update := hopPath("local", l.relayID, "one", 21067, 30022)
	update.Action = "update"
	update.ID = first.Paths[0]
	switched := order(t, l.client, workflow.Intent{Paths: []workflow.PathEdit{update}})
	steps := switched.Plan.Steps
	if len(steps) != 3 || steps[0].Server != l.relayID || steps[1].Server != "local" || steps[2].Server != l.relayID || steps[2].Revision != steps[0].Result || steps[2].Batch.Changes[0].Action != "delete" {
		t.Fatal("old relay removed before the cutover", len(steps))
	}
	ix := l.ix.api.Engine.Store.Snapshot().Rules
	if len(ix) != 1 || ix[0].ListenPort != 30022 || l.hub.api.Engine.Store.Snapshot().Rules[0].RemotePort != 30022 {
		t.Fatal("wrong target")
	}
}
func TestSharedDeletionOrdersBothEntrancesFirst(t *testing.T) {
	l := newLab(t, "direct")
	first := order(t, l.client, l.two())
	in := workflow.Intent{Paths: []workflow.PathEdit{{Action: "delete", ID: first.Paths[0]}, {Action: "delete", ID: first.Paths[1]}}}
	out := order(t, l.client, in)
	if len(out.Plan.Steps) != 3 || out.Plan.Steps[2].Server != l.relayID {
		t.Fatal("shared downstream retired before both fronts")
	}
}

func TestRevokedAppCanBeUnboundWithoutDeletingSharedRule(t *testing.T) {
	l := newLab(t, "direct")
	first := order(t, l.client, l.two())
	p := l.hub.api.flows.Read().Paths[first.Paths[0]]
	url := "/api/work/paths/" + p.ID + "/detach"
	in := map[string]any{"app_id": p.App, "confirm": true}
	o := owner(l.hub)
	tag := `"` + p.Revision + `"`
	o.request("POST", url, in, tag, "", 409)
	o.request("DELETE", "/api/apps/"+p.App, nil, "", "", 200)
	o.request("POST", url, in, "", "", 412)
	o.request("POST", url, in, tag, "", 200)
	c := l.hub.api.flows.Read()
	if len(c.Paths) != 1 || len(l.hub.api.Engine.Store.Snapshot().Rules) != 1 || len(l.ix.api.Engine.Store.Snapshot().Rules) != 1 {
		t.Fatal("released device rules")
	}
	if !c.Owners[workflow.Key(l.relayID, p.Hops[1].Rule)].PathManaged || c.Owners[workflow.Key("local", p.Hops[0].Rule)].PathManaged {
		t.Fatal("shared flag incorrect")
	}
}

func TestRejectLoopBetweenRegisteredPaths(t *testing.T) {
	n := newNode(t)
	p := inventory("edge.example.org")
	p.Targets = append(p.Targets,
		workflow.Target{Host: "edge.example.org", Ports: []integration.Range{{Start: 20002}}},
		workflow.Target{Host: "access.example.com", Ports: []integration.Range{{Start: 41001}}})
	appProfile(t, n, "local", p)
	c := newClient(n, scopedGrant("local"))
	route := func(id, host string, port, remote int) workflow.PathEdit {
		enabled := true
		return workflow.PathEdit{Action: "create", Spec: &workflow.Spec{
			Name: id, External: id, TCP: true, Enabled: &enabled,
			Hops: []workflow.Link{{Server: "local", Listen: "0.0.0.0", Port: port}}, Host: host, Port: remote}}
	}
	first := route("one", "edge.example.org", 20001, 20002)
	second := route("two", "access.example.com", 20002, 41001)
	reject := func(changes ...workflow.PathEdit) {
		t.Helper()
		res := c.request("POST", v1Root+"/paths/preview", workflow.Intent{Paths: changes}, "", "", 409)
		if !strings.Contains(res.Body.String(), "routing_loop") {
			t.Fatal(res.Body.String())
		}
	}
	reject(first, second)
	order(t, c, workflow.Intent{Paths: []workflow.PathEdit{first}})
	reject(second)
	if len(n.api.Engine.Store.Snapshot().Rules) != 1 {
		t.Fatal("preview changed rules")
	}
}
