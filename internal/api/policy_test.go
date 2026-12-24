package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

func appProfile(t *testing.T, n *node, id string, p workflow.Profile) {
	t.Helper()
	c := owner(n)
	var data struct {
		Items []struct {
			Server   string `json:"server_id"`
			Revision string `json:"revision"`
		}
	}
	n.getResult(c.get("/api/work/profiles", 200).Body.Bytes(), &data)
	for _, row := range data.Items {
		if row.Server == id {
			c.request("PUT", "/api/work/profiles/"+id, p, `"`+row.Revision+`"`, "", 200)
			return
		}
	}
	t.Fatal("unregistered test server", id)
}
func inventory(host string) workflow.Profile {
	return workflow.Profile{Group: "test", Roles: []string{"edge"}, AllowApps: true, Addresses: []workflow.Address{
		{Kind: "public", ID: "main", Host: host}, {Kind: "private", ID: "inside", Host: "10.0.0.15"}, {Kind: "client", ID: "nat", Host: "access.example.com", Mapping: []workflow.Mapping{{Listen: 20001, Port: 41001}}}},
		Ports: []integration.Range{{Start: 20000, End: 39999}}, Excluded: []integration.Range{{Start: 20005}}, Reserved: []integration.Range{{Start: 20006}},
		Targets: []workflow.Target{{Host: "192.0.2.6", Ports: []integration.Range{{Start: 443}}}}}
}
func scopedGrant(id string) integration.Grant {
	return integration.Grant{Server: id, Mode: "direct", OwnOnly: true, Scopes: []string{
		"servers:read", "business:read", "ports:read", "rules:read", "targets:read", "rules:create", "rules:manage_own",
		"proposals:read", "proposals:submit", "proposals:cancel", "paths:read", "paths:write", "health:read", "health:check", "test-points:read", "events:read"}}
}
func TestRulePolicyIsSharedAcrossWriteForms(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	n.send("POST", "/api/rules", sampleEdit(20031), "", 200)
	rid := n.api.Engine.Store.Snapshot().Rules[0].ID
	g := scopedGrant("local")
	g.Rules = []string{rid}
	g.Policies = []integration.Policy{
		{Mode: "direct", Ports: []integration.Range{{Start: 20000, End: 20039}}, Targets: []string{"192.0.2.6"}, Destination: []integration.Range{{Start: 443}}, Protocols: []string{"tcp"}},
		{Mode: "request", Ports: []integration.Range{{Start: 20040, End: 20059}}},
		{Mode: "deny", Ports: []integration.Range{{Start: 20038}}},
	}
	client := newClient(n, g)
	base := v1Root + "/servers/local"
	client.get(base+"/permissions", 200)
	list := base + "/rules"
	read := client.get(list, 200)
	tag := read.Header().Get("ETag")
	if !strings.Contains(read.Body.String(), `"can_create":true`) {
		t.Fatal(read.Body.String())
	}
	client.request("DELETE", list+"/"+rid, nil, client.get(list+"/"+rid, 200).Header().Get("ETag"), integration.Random(10), 403)
	for _, port := range []int{20005, 20006, 20038, 20060, 20040, 443} {
		res := client.request("POST", list, sampleEdit(port), tag, integration.Random(10), 403)
		if (port == 20040) != strings.Contains(res.Body.String(), "approval_required") {
			t.Fatal(res.Body.String())
		}
	}
	if len(n.api.Engine.Store.Snapshot().Rules) != 1 {
		t.Fatal("unauthorized change")
	}
	var added integration.Receipt
	raw := client.request("POST", list, sampleEdit(20001), tag, integration.Random(12), 200)
	n.getResult(raw.Body.Bytes(), &added)
	item := list + "/" + added.RuleID
	if !strings.Contains(client.get(item, 200).Body.String(), `"owned":true`) {
		t.Fatal("new app rule not visible")
	}
	tag = client.get(item, 200).Header().Get("ETag")
	for _, key := range []string{"host", "port", "tcp", "udp", "outside", "approval"} {
		body := sampleEdit(20001)
		switch key {
		case "host":
			body.RemoteHost = "127.0.0.1"
		case "port":
			body.RemotePort = 22
		case "tcp":
			*body.TCP = false
			*body.UDP = true
		case "udp":
			*body.UDP = true
		case "outside":
			body.ListenPort = 23001
		case "approval":
			body.ListenPort = 20043
		}
		client.request("PUT", item, body, tag, integration.Random(10), 403)
	}
	client.request("PATCH", item, map[string]bool{"enabled": true}, tag, integration.Random(12), 200)
	n.api.flows = workflow.Open(n.api.Engine.DataDir)
	tag = client.get(item, 200).Header().Get("ETag")
	next := sampleEdit(20002)
	client.request("PUT", item, next, tag, integration.Random(12), 200)
	other := newClient(n, scopedGrant("local"))
	other.get(item, 404)
	other.request("DELETE", item, nil, tag, integration.Random(12), 403)
	bad := ops.RuleEdits{Changes: []ops.RuleEdit{{Action: "create", Rule: sampleEdit(20021)}, {Action: "create", Rule: sampleEdit(20038)}}}
	client.request("POST", base+"/changes/preview", bad, client.get(list, 200).Header().Get("ETag"), "", 403)
	client.request("DELETE", item, nil, client.get(item, 200).Header().Get("ETag"), integration.Random(12), 200)
	if len(n.api.Engine.Store.Snapshot().Rules) != 1 {
		t.Fatal("lost manual rule")
	}
	if len(n.api.flows.Read().Owners) != 0 {
		t.Fatal("owner retained after delete")
	}
}

func TestBusinessInventoryPortPoolAndGroupGrant(t *testing.T) {
	n := newNode(t)
	p := inventory("example.com")
	appProfile(t, n, "local", p)
	g := integration.Grant{Group: "test", Scopes: []string{"servers:read", "business:read", "ports:read"}}
	c := newClient(n, g)
	base := v1Root + "/servers/local"
	data := c.get(base, 200).Body.String()
	if !strings.Contains(data, "access.example.com") || !strings.Contains(data, "41001") || strings.Contains(data, "10.0.0.15") || strings.Contains(data, "192.0.2.6") {
		t.Fatal(data)
	}
	got := c.request("POST", base+"/ports", portQuery{Start: 20003, Count: 3, Listen: "::", TCP: true}, "", "", 200)
	if !strings.Contains(got.Body.String(), "20007") || !strings.Contains(got.Body.String(), "20009") {
		t.Fatal(got.Body.String())
	}
	n.send("POST", "/api/rules", sampleEdit(20011), "", 200)
	for _, test := range []struct {
		listen string
		tcp    bool
		reason string
	}{{"::", true, "listener_conflict"}, {"127.0.0.2", true, "exclusive_port"}, {"0.0.0.0", false, "exclusive_port"}} {
		data := c.request("POST", base+"/ports", portQuery{Ports: []int{20011}, Listen: test.listen, TCP: test.tcp, UDP: !test.tcp}, "", "", 200)
		if !strings.Contains(data.Body.String(), test.reason) {
			t.Fatal(data.Body.String())
		}
	}
	p.Group = "another-group"
	appProfile(t, n, "local", p)
	c.get(base, 404)
	if strings.Contains(c.get(v1Root+"/servers", 403).Body.String(), "example.com") {
		t.Fatal("group access not revoked")
	}
}
func TestPausedAppAndOAuthSubjectCannotElevate(t *testing.T) {
	n := newNode(t)
	c := newClient(n, scopedGrant("local"))
	owner(n).request("POST", "/api/apps/"+c.id+"/pause", nil, "", "", 200)
	c.get(v1Root+"/capabilities", 401)
	owner(n).request("POST", "/api/apps/"+c.id+"/resume", nil, "", "", 200)
	c.get(v1Root+"/capabilities", 200)
	limited := scopedGrant("local")
	w := model.Operator{ID: "op", Role: "operate", Servers: []string{"local"}}
	if (integration.Application{Registration: integration.Registration{Subject: "op", Grants: []integration.Grant{limited}}}).SubjectValid(model.State{Operators: []model.Operator{w}}) {
		t.Fatal("operation-only user could delegate change")
	}
	raw, _ := json.Marshal(map[string]any{"ports": []int{1}, "listen_addr": "0.0.0.0", "tcp": true, "command": "invalid"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", v1Root+"/servers/local/ports", bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	n.handler.ServeHTTP(rec, req)
	if rec.Code != 400 {
		t.Fatal(rec.Code)
	}
}

func TestUpdateRequiresToggleForStateChange(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("client.example.org"))
	n.send("POST", "/api/rules", sampleEdit(20555), "", 200)
	r := n.api.Engine.Store.Snapshot().Rules[0]
	g := integration.Grant{Server: "local", Mode: "direct", Rules: []string{r.ID}, Scopes: []string{"servers:read", "rules:read", "targets:read", "rules:update"}}
	c := newClient(n, g)
	item := v1Root + "/servers/local/rules/" + r.ID
	tag := c.get(item, 200).Header().Get("ETag")
	change := sampleEdit(20556)
	*change.Enabled = true
	c.request("PUT", item, change, tag, integration.Random(12), 403)
	intent := workflow.Intent{Rules: []workflow.RuleGroup{{Server: "local", Changes: []ops.RuleEdit{{Action: "update", ID: r.ID, Rule: change}}}}}
	planned(t, c, "changes", intent, 403)
	*change.Enabled = false
	c.request("PUT", item, change, tag, integration.Random(12), 200)
	got := n.api.Engine.Store.Snapshot().Rules[0]
	if got.Enabled || got.ListenPort != 20556 {
		t.Fatal("wrong update result")
	}
}

func TestRestrictedGrantAfterOwningRules(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	g := scopedGrant("local")
	client := newClient(n, g)
	base := v1Root + "/servers/local/rules"
	var ids []string
	for _, port := range []int{20567, 20568} {
		res := client.request("POST", base, sampleEdit(port), client.get(base, 200).Header().Get("ETag"), integration.Random(12), 200)
		var rec integration.Receipt
		n.getResult(res.Body.Bytes(), &rec)
		ids = append(ids, rec.RuleID)
	}
	grant := n.api.apps.Read().Apps[client.id].Registration
	grant.Grants = []integration.Grant{{Server: "local", Rules: ids[:1], Scopes: []string{"servers:read", "rules:read", "rules:toggle"}}}
	owner(n).request("PUT", "/api/apps/"+client.id, grant, "", "", 200)
	list := client.get(base, 200).Body.String()
	if !strings.Contains(list, ids[0]) || strings.Contains(list, ids[1]) {
		t.Fatal("retained discarded rule")
	}
	client.get(base+"/"+ids[1], 404)
	client.request("PATCH", base+"/"+ids[1], map[string]bool{"enabled": true}, client.get(base+"/"+ids[0], 200).Header().Get("ETag"), integration.Random(12), 404)

	// Selecting every scope must preserve a fixed ID range, even for rules
	// this same application created before its authorization was narrowed.
	all := fullGrant("local")
	all.Mode, all.ListedOnly = "direct", true
	grant.Grants = []integration.Grant{all}
	owner(n).request("PUT", "/api/apps/"+client.id, grant, "", "", 400)
	all.Rules = ids[:1]
	grant.Grants[0] = all
	owner(n).request("PUT", "/api/apps/"+client.id, grant, "", "", 200)
	client.get(base+"/"+ids[0], 200)
	client.get(base+"/"+ids[1], 404)
	client.request("POST", base, sampleEdit(20569), client.get(base, 200).Header().Get("ETag"), integration.Random(12), 403)
	all.Rules = nil
	all.Write = ids[:1]
	grant.Grants[0] = all
	owner(n).request("PUT", "/api/apps/"+client.id, grant, "", "", 200)
	other := client.get(base+"/"+ids[1], 200)
	if !strings.Contains(other.Body.String(), `"can_edit":false`) {
		t.Fatal("unexpected write to an unlisted owned rule")
	}
	client.request("DELETE", base+"/"+ids[1], nil, other.Header().Get("ETag"), integration.Random(12), 403)
	client.request("PATCH", base+"/"+ids[0], map[string]bool{"enabled": true}, client.get(base+"/"+ids[0], 200).Header().Get("ETag"), integration.Random(12), 200)
}

func TestPortPreviewSkipsExplicitProhibitions(t *testing.T) {
	n := newNode(t)
	p := inventory("client.example.org")
	p.Ports = []integration.Range{{Start: 27090, End: 27095}, {Start: 24000, End: 24012}}
	appProfile(t, n, "local", p)
	g := scopedGrant("local")
	g.Policies = []integration.Policy{{Mode: "direct", Ports: []integration.Range{{Start: 24000, End: 24012}}}, {Mode: "deny", Ports: []integration.Range{{Start: 24000, End: 24002}}}}
	c := newClient(n, g)
	check := portQuery{Count: 2, Listen: "0.0.0.0", TCP: true}
	result := c.request("POST", v1Root+"/servers/local/ports", check, "", "", 200)
	if !strings.Contains(result.Body.String(), "24003") || !strings.Contains(result.Body.String(), "24004") {
		t.Fatal(result.Body.String())
	}
	one := hopPath("local", "local", "auto", 0, 0)
	one.Spec.Hops = one.Spec.Hops[:1]
	row := order(t, c, workflow.Intent{Paths: []workflow.PathEdit{one}})
	if n.api.flows.Read().Paths[row.Paths[0]].Hops[0].Port != 24003 {
		t.Fatal("allocated a denied port")
	}
}

func TestEffectiveActionDiscovery(t *testing.T) {
	n := newNode(t)
	g := scopedGrant("local")
	c := newClient(n, g)
	check := func(client apiClient, create, ask bool, mode, reason string) {
		t.Helper()
		data := client.get(v1Root+"/servers/local/permissions", 200)
		var rights struct {
			Create  bool              `json:"can_create"`
			Ask     bool              `json:"requires_approval"`
			Actions map[string]string `json:"actions"`
			Reason  string            `json:"denied_reason"`
		}
		n.getResult(data.Body.Bytes(), &rights)
		if rights.Create != create || rights.Ask != ask || rights.Actions["create"] != mode || rights.Reason != reason {
			t.Fatal(data.Body.String())
		}
	}
	check(c, true, false, "direct", "")
	appProfile(t, n, "local", inventory("edge.example.org"))
	check(c, true, false, "direct", "")
	g.Policies = []integration.Policy{
		{Mode: "direct", Ports: []integration.Range{{Start: 20000, End: 20019}}},
		{Mode: "request", Ports: []integration.Range{{Start: 20020, End: 20039}}},
	}
	g.MaxRules = 1
	c = newClient(n, g)
	check(c, true, true, "mixed", "")
	view := planned(t, c, "changes", singleRequest(20001), 200)
	j := submitTicket(t, c, "changes", singleRequest(20001), view, integration.Random(12), 202)
	execute(t, n, j.ID, "start", "success")
	check(c, false, true, "deny", "")
}

func TestDisabledAppAccessDoesNotBlockOwner(t *testing.T) {
	n := newNode(t)
	c := newClient(n, scopedGrant("local"))
	p := inventory("edge.example.org")
	p.AllowApps = false
	appProfile(t, n, "local", p)
	c.get(v1Root+"/servers/local", 404)
	planned(t, c, "changes", singleRequest(20101), 403)
	path := hopPath("local", "unused", "owner-only", 20101, 30101)
	path.Spec.Hops = path.Spec.Hops[:1]
	owner(n).request("POST", "/api/work/preview", workflow.Intent{Paths: []workflow.PathEdit{path}}, "", "", 200)
	g := scopedGrant("local")
	var forged integration.Grant
	safe, _ := json.Marshal(g)
	if err := json.Unmarshal(append(safe[:len(safe)-1], []byte(`,"Internal":true}`)...), &forged); err != nil || forged.Internal {
		t.Fatal("internal flag accessible on wire")
	}
}
