package ops

import (
	"testing"

	"realmctl/internal/model"
)

func TestPortWhitelistBlocksRule(t *testing.T) {
	st := model.NewState()
	if _, err := AddRule(&st, RuleIn{ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "203.0.113.8", RemotePort: 8443}); err == nil {
		t.Fatal("rule without port allow should fail")
	}
	if _, err := AddAllow(&st, AllowIn{Kind: "port", Value: "440-450"}); err != nil {
		t.Fatal(err)
	}
	rule, err := AddRule(&st, RuleIn{ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "land.example.com", RemotePort: 8443, TCP: boolPtr(true), UDP: boolPtr(false)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddRule(&st, RuleIn{ListenAddr: "127.0.0.1", ListenPort: 443, RemoteHost: "203.0.113.8", RemotePort: 1}); err == nil {
		t.Fatal("duplicate port should fail")
	}
	if err := DeleteAllow(&st, findAllow(&st, "port")); err == nil {
		t.Fatal("deleting a used port should fail")
	}
	if err := DeleteRule(&st, rule.ID); err != nil {
		t.Fatal(err)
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
	if _, err := AddAllow(&st, AllowIn{Kind: "cidr", Value: "0.0.0.0/0"}); err == nil {
		t.Fatal("reject /0")
	}
}

func findAllow(st *model.State, kind string) string {
	for _, item := range st.Allows {
		if item.Kind == kind {
			return item.ID
		}
	}
	return ""
}
