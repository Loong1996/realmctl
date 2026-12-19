package ops

import (
	"testing"

	"realmctl/internal/model"
)

func TestRestrictedRulesNeverBecomeGlobalImplicitly(t *testing.T) {
	st := model.NewState()
	entry, err := AddAllow(&st, AllowIn{Kind: "ip", Value: "198.51.100.4", Scoped: boolPtr(true)})
	if err != nil {
		t.Fatal(err)
	}
	r := mapping(9900, 443)
	r.RemoteHost = "app.example.org"
	r.Policy = "selected"
	r.SourceIDs = []string{entry.ID}
	rule, err := AddRule(&st, r.RuleIn)
	if err != nil {
		t.Fatal(err)
	}
	if DeleteAllow(&st, entry.ID) == nil {
		t.Fatal("deleted a referenced address")
	}
	if _, err := SetAllowEnabled(&st, entry.ID, false); err != nil || !st.Allows[0].Scoped {
		t.Fatal(err)
	}
	if _, err := SetRuleEnabled(&st, rule.ID, false); err != nil {
		t.Fatal(err)
	}
	r.ID = rule.ID
	r.SourceIDs = nil
	r.Policy = ""
	if _, err := UpdateRule(&st, rule.ID, r.RuleIn); err != nil {
		t.Fatal(err)
	}
	change := TargetChange{Host: r.RemoteHost, Revision: Targets(st)[0].Revision, Save: &TargetIn{Host: r.RemoteHost, Ports: []PortIn{r}}}
	if _, err = ChangeTarget(&st, change); err != nil {
		t.Fatal(err)
	}
	if st.Rules[0].Policy != "selected" || st.Rules[0].SourceIDs[0] != entry.ID {
		t.Fatal("accidental broadening")
	}
	r.Policy = "selected"
	r.SourceIDs = []string{"missing"}
	if _, err = UpdateRule(&st, rule.ID, r.RuleIn); err == nil {
		t.Fatal("invalid reference")
	}
	r.Policy = "inherit"
	r.SourceIDs = nil
	if _, err = UpdateRule(&st, rule.ID, r.RuleIn); err != nil {
		t.Fatal(err)
	}
	if err = DeleteAllow(&st, entry.ID); err != nil {
		t.Fatal(err)
	}
}
