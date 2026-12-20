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
