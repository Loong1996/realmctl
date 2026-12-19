package firewall

import (
	"strings"
	"testing"

	"realmctl/internal/model"
)

func TestRulePoliciesAcrossBackends(t *testing.T) {
	st := model.NewState()
	st.Allows = []model.Allow{
		{ID: "a", Kind: "ip", Value: "192.0.2.8", Enabled: true},
		{ID: "b", Kind: "domain", Value: "private.example.org", Enabled: true, Scoped: true, Resolved: []string{"198.51.100.4", "2001:db8::5"}},
		{ID: "c", Kind: "cidr", Value: "0.0.0.0/0", Enabled: false},
	}
	st.Rules = []model.Rule{
		{ListenAddr: "::", ListenPort: 8080, Enabled: true, TCP: true},
		{ListenAddr: "::", ListenPort: 8090, Enabled: true, TCP: true, UDP: true, Policy: "selected", SourceIDs: []string{"b"}},
		{ListenAddr: "::", ListenPort: 8091, Enabled: true, TCP: true, UDP: true, Policy: "selected", SourceIDs: []string{"c"}},
	}
	p := Build(st)
	if p.BlockedPorts() != 1 || len(p.V4) != 1 || p.V4[0] != "192.0.2.8" || len(p.V6) != 0 {
		t.Fatal(p)
	}
	nft := p.NFT()
	for _, want := range []string{"set src4_p8090", "set src6_p8090", "tcp dport { 8090 } ip saddr @src4_p8090 accept", "udp dport { 8090 } ip6 saddr @src6_p8090 accept", "tcp dport { 8091 } drop"} {
		if !strings.Contains(nft, want) {
			t.Fatal(nft, want)
		}
	}
	if strings.Contains(nft, "dport { 8091 } ip") || strings.Contains(nft, "8090 } ip saddr @src4 accept") {
		t.Fatal(nft)
	}
	for _, sets := range []bool{false, true} {
		raw := p.IPTablesScript(sets)
		for _, line := range strings.Split(raw, "\n") {
			if strings.Contains(line, "8091 -j ACCEPT") || strings.Contains(line, "8090 -j ACCEPT") && strings.Contains(line, "realmctl4") {
				t.Fatal(line)
			}
		}
		if !strings.Contains(raw, "-s 198.51.100.4 --dport 8090 -j ACCEPT") {
			t.Fatal(raw)
		}
	}
	for _, g := range grantsOf(p) {
		if g.Port == 8091 || (g.Source == "192.0.2.8") != (g.Port == 8080) {
			t.Fatal(g)
		}
	}
	st.Rules = st.Rules[:1]
	cover := Cover(p, Build(st))
	if cover.SourcesFor(8090).V4[0] != "198.51.100.4" || len(cover.SourcesFor(8091).V4) != 0 {
		t.Fatal("previous scope lost while stopping")
	}
}
