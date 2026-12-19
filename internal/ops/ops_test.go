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
