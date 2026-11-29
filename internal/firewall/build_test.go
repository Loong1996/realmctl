package firewall

import (
	"strings"
	"testing"

	"realmctl/internal/model"
)

func TestBuildDropsWhenNoSource(t *testing.T) {
	st := model.NewState()
	st.Rules = []model.Rule{{
		Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "203.0.113.8", RemotePort: 8443, TCP: true, UDP: true,
	}}
	plan := Build(st)
	script := plan.NFT()
	if !strings.Contains(script, "tcp dport { 443 } drop") {
		t.Fatalf("missing drop:\n%s", script)
	}
	if strings.Index(script, "iif \"lo\" accept") < 0 || strings.Index(script, "iif \"lo\" accept") > strings.Index(script, "tcp dport { 443 } drop") {
		t.Fatalf("loopback accept must precede the drop:\n%s", script)
	}
	tx := plan.NFTTransaction()
	if strings.Index(tx, "add table inet realmctl") > strings.Index(tx, "delete table inet realmctl") {
		t.Fatalf("nft replace is not one transaction:\n%s", tx)
	}
	if strings.Contains(script, "accept") && strings.Contains(script, "saddr") {
		t.Fatalf("empty source list should not accept:\n%s", script)
	}
}

func TestBuildAcceptsResolvedDomain(t *testing.T) {
	st := model.NewState()
	st.Allows = []model.Allow{
		{Kind: "ip", Value: "203.0.113.10", Enabled: true},
		{Kind: "cidr", Value: "198.51.100.0/24", Enabled: true},
		{Kind: "domain", Value: "home.example.com", Enabled: true, Resolved: []string{"192.0.2.9", "2001:db8::5"}},
	}
	st.Rules = []model.Rule{{
		Enabled: true, ListenPort: 443, TCP: true, UDP: false,
	}}
	plan := Build(st)
	if len(plan.UDPPorts) != 0 || len(plan.TCPPorts) != 1 {
		t.Fatalf("ports %+v %+v", plan.TCPPorts, plan.UDPPorts)
	}
	script := plan.NFT()
	for _, want := range []string{"203.0.113.10", "198.51.100.0/24", "192.0.2.9", "2001:db8::5", "tcp dport { 443 } drop"} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %s in\n%s", want, script)
		}
	}
	ipt := plan.IPTablesScript(true)
	if !strings.Contains(ipt, "ipset add realmctl4 203.0.113.10") {
		t.Fatalf("iptables script:\n%s", ipt)
	}
	if !strings.Contains(ipt, "--match-set realmctl4 src --dport 443") {
		t.Fatalf("missing match-set:\n%s", ipt)
	}
}

func TestIdleClears(t *testing.T) {
	plan := Build(model.NewState())
	if !plan.Idle {
		t.Fatal("expected idle")
	}
	if !strings.Contains(plan.IPTablesScript(true), "iptables -D INPUT -j REALMCTL") {
		t.Fatal(plan.IPTablesScript(true))
	}
}
