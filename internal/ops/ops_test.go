package ops

import (
	"testing"

	"realmctl/internal/model"
)

func TestRuleUsesListenPort(t *testing.T) {
	st := model.NewState()
	rule, err := AddRule(&st, RuleIn{ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "land.example.com", RemotePort: 8443, TCP: boolPtr(true), UDP: boolPtr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if rule.ListenPort != 443 {
		t.Fatal(rule.ListenPort)
	}
	if _, err := AddRule(&st, RuleIn{ListenAddr: "127.0.0.1", ListenPort: 443, RemoteHost: "203.0.113.8", RemotePort: 1}); err == nil {
		t.Fatal("duplicate port should fail")
	}
	if err := DeleteRule(&st, rule.ID); err != nil {
		t.Fatal(err)
	}
	for _, port := range []int{22, 8686, 8687} {
		if _, err := AddRule(&st, RuleIn{ListenAddr: "0.0.0.0", ListenPort: port, RemoteHost: "203.0.113.8", RemotePort: 1}); err == nil {
			t.Fatalf("port %d should be reserved", port)
		}
	}
	if _, err := AddRule(&st, RuleIn{ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "203.0.113.8", RemotePort: 1, TCP: boolPtr(true)}); err != nil {
		t.Fatal(err)
	}
	listen := "0.0.0.0:443"
	if _, err := UpdateSettings(&st, SettingsIn{APIListen: &listen}); err == nil {
		t.Fatal("panel port should not collide with a forward")
	}
	control := "127.0.0.1:8687"
	if _, err := UpdateSettings(&st, SettingsIn{APIListen: &control}); err == nil {
		t.Fatal("panel port should not be the control port")
	}
}

func TestAllowCanonical(t *testing.T) {
	st := model.NewState()
	item, err := AddAllow(&st, AllowIn{Kind: "cidr", Value: "10.1.2.3/24"})
	if err != nil {
		t.Fatal(err)
	}
	if item.Value != "10.1.2.0/24" {
		t.Fatal(item.Value)
	}
	if _, err := AddAllow(&st, AllowIn{Kind: "domain", Value: "Home.Example.com"}); err != nil {
		t.Fatal(err)
	}
	if st.Allows[1].Value != "home.example.com" {
		t.Fatal(st.Allows[1].Value)
	}
	v4, err := AddAllow(&st, AllowIn{Kind: "cidr", Value: "1.2.3.4/0"})
	if err != nil {
		t.Fatal(err)
	}
	if v4.Value != "0.0.0.0/0" {
		t.Fatal(v4.Value)
	}
	v6, err := AddAllow(&st, AllowIn{Kind: "cidr", Value: "0:0:0:0:0:0:0:0/0"})
	if err != nil {
		t.Fatal(err)
	}
	if v6.Value != "::/0" {
		t.Fatal(v6.Value)
	}
	for _, bad := range []string{"", "not-a-cidr", "10.0.0.0/33", "gggg::/0"} {
		if _, err := AddAllow(&st, AllowIn{Kind: "cidr", Value: bad}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestPeerAddressesAndPortReservation(t *testing.T) {
	for _, host := range []string{"relay-b:8688", "nas.example.com:9443", "[2001:db8::2]:8688", "10.0.0.2:8688"} {
		if addr, err := PeerAddress(host); err != nil || addr != host {
			t.Fatal(host, addr, err)
		}
	}
	for _, host := range []string{"", "https://b.example:8688", "user@host:8688", "host/path:8688", "host:0", "host:99999", "[::]:8688", "0.0.0.0:8688"} {
		if _, err := PeerAddress(host); err == nil {
			t.Fatalf("unexpectedly accepted %q", host)
		}
	}
	st := model.NewState()
	st.Settings.PeerListen = "10.0.0.1:8688"
	if _, err := AddRule(&st, RuleIn{ListenAddr: "0.0.0.0", ListenPort: 8688, RemoteHost: "10.0.0.2", RemotePort: 443}); err == nil {
		t.Fatal("accepted peer listener as forwarding port")
	}
	addr := "127.0.0.1:8688"
	if _, err := UpdateSettings(&st, SettingsIn{APIListen: &addr}); err == nil {
		t.Fatal("accepted peer listener as panel port")
	}
}

func TestEntryHostSettings(t *testing.T) {
	st := model.NewState()
	for raw, want := range map[string]string{
		"  Edge.Example.COM. ": "edge.example.com",
		"192.0.2.18":           "192.0.2.18",
		"[2001:0db8::2]":       "2001:db8::2",
		"2001:db8::f":          "2001:db8::f",
		" ":                    "",
	} {
		restart, err := UpdateSettings(&st, SettingsIn{EntryHost: &raw})
		if err != nil || restart || st.Settings.EntryHost != want {
			t.Fatalf("address %q: got %q, restart=%v err=%v", raw, st.Settings.EntryHost, restart, err)
		}
	}
	before := st.Settings.EntryHost
	for _, raw := range []string{"https://edge.example.com", "edge.example.com:8443", "1.2.3.4/24",
		"[2001:db8::1]:443", "::", "0.0.0.0", "ff02::1", "224.0.0.1", "999.1.2.3", "[example.org]", "[2001:db8::1", "*.example.net"} {
		if _, err := UpdateSettings(&st, SettingsIn{EntryHost: &raw}); err == nil || st.Settings.EntryHost != before {
			t.Fatalf("invalid address %q persisted or accepted", raw)
		}
	}
}

func TestPortEditsKeepUnmergedEntryHosts(t *testing.T) {
	st := model.NewState()
	st.Targets = map[string]model.Target{}
	for i, host := range []string{"192.0.2.1", "192.0.2.2"} {
		in := mapping(8001+i, 443).RuleIn
		in.RemoteHost = host
		if _, err := AddRule(&st, in); err != nil {
			t.Fatal(err)
		}
		st.Targets[host] = model.Target{Name: host, EntryHost: []string{"one.example.org", "two.example.org"}[i]}
	}
	model.Normalize(&st)
	first := Targets(st)[0]
	edit := &TargetIn{Host: first.Host, Target: model.Target{Name: "NAS"}, Ports: []PortIn{mapping(8111, 443)}}
	edit.Ports[0].ID = st.Rules[0].ID
	if _, err := ChangeTarget(&st, TargetChange{Host: first.Host, Revision: first.Revision, Save: edit}); err != nil {
		t.Fatal(err)
	}
	if st.Settings.EntryHost != "" || st.Targets[first.Host].EntryHost != "one.example.org" || st.Targets[first.Host].Name != "NAS" {
		t.Fatalf("port edit overwrote the old address: %v", st.Targets)
	}
	shared := "relay.example.org"
	if _, err := UpdateSettings(&st, SettingsIn{EntryHost: &shared}); err != nil {
		t.Fatal(err)
	}
	for _, target := range st.Targets {
		if target.EntryHost != "" || target.Name == "" {
			t.Fatal(target)
		}
	}
}
