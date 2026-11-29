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
		Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 443, TCP: true, UDP: false,
	}}
	plan := Build(st)
	if len(plan.Ports) != 1 || plan.Ports[0] != (Port{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}) {
		t.Fatalf("ports %+v", plan.Ports)
	}
	script := plan.NFT()
	for _, want := range []string{"203.0.113.10", "198.51.100.0/24", "192.0.2.9", "2001:db8::5", "tcp dport { 443 } drop"} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %s in\n%s", want, script)
		}
	}
	ipt := plan.IPTablesScript(true)
	if !strings.Contains(ipt, "ipset add realmctl4-new 203.0.113.10 -exist") || !strings.Contains(ipt, "ipset swap realmctl4-new realmctl4") {
		t.Fatalf("iptables script:\n%s", ipt)
	}
	if !strings.Contains(ipt, "--match-set realmctl4 src --dport 443") {
		t.Fatalf("missing match-set:\n%s", ipt)
	}
}

func TestSetsMergeOverlaps(t *testing.T) {
	st := model.NewState()
	st.Allows = []model.Allow{
		{Kind: "cidr", Value: "203.0.113.0/24", Enabled: true},
		{Kind: "ip", Value: "203.0.113.10", Enabled: true},
		{Kind: "cidr", Value: "2001:db8::/32", Enabled: true},
		{Kind: "ip", Value: "2001:db8::1", Enabled: true},
	}
	st.Rules = []model.Rule{{Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 443, TCP: true}}
	script := Build(st).NFT()
	// Without auto-merge nft rejects the ruleset: "conflicting intervals specified".
	if strings.Count(script, "auto-merge") != 2 {
		t.Fatalf("both sets need auto-merge:\n%s", script)
	}
}

func TestListenAddressScopesFilter(t *testing.T) {
	st := model.NewState()
	st.Allows = []model.Allow{
		{Kind: "ip", Value: "198.51.100.7", Enabled: true},
		{Kind: "ip", Value: "2001:db8::7", Enabled: true},
	}
	st.Rules = []model.Rule{
		{Enabled: true, ListenAddr: "203.0.113.1", ListenPort: 443, TCP: true},
		{Enabled: true, ListenAddr: "::", ListenPort: 8443, TCP: true, UDP: true},
	}
	plan := Build(st)
	script := plan.NFT()
	for _, want := range []string{
		"ip daddr 203.0.113.1 tcp dport { 443 } ip saddr @src4 accept",
		"ip daddr 203.0.113.1 tcp dport { 443 } drop",
		"meta nfproto ipv4 tcp dport { 8443 } ip saddr @src4 accept",
		"meta nfproto ipv6 tcp dport { 8443 } ip6 saddr @src6 accept",
		"meta nfproto ipv6 udp dport { 8443 } drop",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("missing %q:\n%s", want, script)
		}
	}
	if strings.Contains(script, "ip daddr 203.0.113.1 tcp dport { 443 } ip6 saddr") {
		t.Fatalf("an IPv4 listen address cannot take IPv6 sources:\n%s", script)
	}
	v4 := strings.Join(ruleLines(plan, true, plan.V4, "realmctl4", false), "\n")
	v6 := strings.Join(ruleLines(plan, true, plan.V6, "realmctl6", true), "\n")
	if !strings.Contains(v4, "-p tcp -d 203.0.113.1 --dport 443 -j DROP") {
		t.Fatalf("iptables v4:\n%s", v4)
	}
	if strings.Contains(v6, "203.0.113.1") {
		t.Fatalf("ip6tables got an IPv4 address:\n%s", v6)
	}
}

func TestIPv4WildcardDoesNotFilterIPv6(t *testing.T) {
	st := model.NewState()
	st.Allows = []model.Allow{
		{Kind: "ip", Value: "198.51.100.7", Enabled: true},
		{Kind: "ip", Value: "2001:db8::7", Enabled: true},
	}
	st.Rules = []model.Rule{{Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 443, TCP: true}}
	plan := Build(st)
	script := plan.NFT()
	if !strings.Contains(script, "meta nfproto ipv4 tcp dport { 443 } drop") {
		t.Fatalf("missing IPv4 wildcard drop:\n%s", script)
	}
	if strings.Contains(script, "meta nfproto ipv6") || strings.Contains(script, "ip6 saddr") {
		t.Fatalf("IPv4 wildcard leaked into IPv6:\n%s", script)
	}
	v6 := strings.Join(ruleLines(plan, true, plan.V6, "realmctl6", true), "\n")
	if strings.Contains(v6, "--dport 443") {
		t.Fatalf("IPv4 wildcard leaked into ip6tables:\n%s", v6)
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
