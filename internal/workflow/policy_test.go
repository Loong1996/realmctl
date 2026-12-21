package workflow

import (
	"testing"

	"realmctl/internal/integration"
	"realmctl/internal/model"
)

func TestRestrictiveRowCoversWildcardAndDualProtocol(t *testing.T) {
	c := NewCatalog()
	c.Profiles["local"] = Profile{AllowApps: true, Targets: []Target{{Host: "192.0.2.4", Ports: []integration.Range{{Start: 443}}}}}
	r := model.Rule{ID: "r", ListenAddr: "0.0.0.0", ListenPort: 20005, TCP: true, UDP: true, RemoteHost: "192.0.2.4", RemotePort: 443}
	g := integration.Grant{Server: "local", Mode: "direct", Scopes: integration.AllScopes, Policies: []integration.Policy{
		{Mode: "direct"}, {Mode: "deny", Listen: []string{"192.0.2.3/32"}, Protocols: []string{"udp"}},
	}}
	if c.Endpoint(g, "create", r, "").Allowed() || VisibleEndpoint(g, r, "") {
		t.Fatal("wildcard dual listener exceeded restriction")
	}
	g.Policies[1].Mode = "request"
	if d := c.Endpoint(g, "create", r, ""); d.Mode != integration.Request {
		t.Fatal(d)
	}
	r.UDP = false
	if d := c.Endpoint(g, "create", r, ""); d.Mode != integration.Direct {
		t.Fatal(d)
	}
	r.UDP = true
	g.Policies = g.Policies[1:]
	if d := c.Endpoint(g, "create", r, ""); d.Allowed() {
		t.Fatal("narrow approval row authorized wider request")
	}
}

func TestListedOnlyAppliesToAllScopesIncludingOwnedRules(t *testing.T) {
	c := NewCatalog()
	c.Profiles["local"] = Profile{AllowApps: true, Targets: []Target{{Host: "192.0.2.4", Ports: []integration.Range{{Start: 443}}}}}
	r := model.Rule{ID: "owned", Created: "created", ListenAddr: "0.0.0.0", ListenPort: 20000, TCP: true, RemoteHost: "192.0.2.4", RemotePort: 443}
	app := integration.Application{ID: "controller", Registration: integration.Registration{Tenant: "test"}}
	c.Owners[Key("local", r.ID)] = Owner{App: app.ID, Tenant: app.Tenant, Created: r.Created, Fingerprint: Fingerprint(r)}
	g := integration.Grant{Server: "local", Mode: "direct", Scopes: integration.AllScopes, Rules: []string{"other"}, ListedOnly: true}
	if c.Visible(app, g, r) || g.CanAct("create", false) || c.Decide(app, g, "create", r, "").Allowed() {
		t.Fatal("fixed selection allowed creation or an unlisted rule")
	}
	g.Rules = nil
	g.Write = []string{"other"}
	if !c.Visible(app, g, r) || c.Decide(app, g, "delete", r, "").Allowed() || c.Decide(app, g, "reuse", r, "").Allowed() {
		t.Fatal("write-only selection changed visibility or allowed unlisted write")
	}
	g.ListedOnly = false
	if !c.Decide(app, g, "delete", r, "").Allowed() || !g.CanAct("create", false) {
		t.Fatal("lost an existing independent owner grant")
	}
}
