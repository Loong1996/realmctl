package ops

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"realmctl/internal/model"
)

func mapping(listen, remote int) PortIn {
	return PortIn{RuleIn: RuleIn{
		ListenAddr: "0.0.0.0", ListenPort: listen, RemotePort: remote,
		Enabled: boolPtr(true), TCP: boolPtr(true), UDP: boolPtr(false),
	}}
}

func TestTargetsGroupLegacyRulesAndRetainIdentities(t *testing.T) {
	st := model.NewState()
	var ids []string
	for i, host := range []string{"NAS.Example.com.", "192.0.2.1", "nas.example.com"} {
		in := mapping(10001+i, 443+i).RuleIn
		in.RemoteHost = host
		in.Enabled = boolPtr(i != 2)
		r, err := AddRule(&st, in)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
	}
	machines := Targets(st)
	if len(machines) != 2 || machines[0].Host != "nas.example.com" || machines[1].Host != "192.0.2.1" {
		t.Fatal(machines)
	}
	original := model.Clone(st)
	// An unrelated edit must not invalidate this form.
	if _, err := SetRuleEnabled(&st, ids[1], false); err != nil {
		t.Fatal(err)
	}
	body := &TargetIn{Host: "192.0.2.20", Target: model.Target{Name: "文件服务", EntryHost: "Relay.Example.Com."},
		Ports: []PortIn{mapping(10003, 80), mapping(10001, 443), mapping(10443, 8443)}}
	body.Ports[0].ID = ids[0]
	body.Ports[1].ID = ids[2]
	body.Ports[1].Enabled = boolPtr(false)
	change := TargetChange{Host: machines[0].Host, Revision: machines[0].Revision, Save: body}
	res, err := ChangeTarget(&st, change)
	if err != nil || res.Count != 3 || res.Removed != 0 || len(st.Rules) != 4 {
		t.Fatal(res, err)
	}
	if st.Rules[0].ListenPort != 10003 || st.Rules[2].ListenPort != 10001 || st.Rules[1].Enabled || st.Rules[2].Enabled {
		t.Fatal(st.Rules)
	}
	for i, r := range original.Rules {
		if r.ID != st.Rules[i].ID || r.Created != st.Rules[i].Created {
			t.Fatal("lost rule identity")
		}
	}
	if st.Targets[body.Host].EntryHost != "relay.example.com" {
		t.Fatal(st.Targets)
	}
	if _, err := ChangeTarget(&st, change); !errors.Is(err, ErrStaleTarget) {
		t.Fatal("stale form accepted", err)
	}
	rev := Targets(st)[0].Revision
	body.Ports = body.Ports[:1]
	body.RemoveIDs = []string{ids[2], st.Rules[3].ID}
	res, err = ChangeTarget(&st, TargetChange{Host: body.Host, Revision: rev, Save: body})
	if err != nil || res.Removed != 2 || len(st.Rules) != 2 {
		t.Fatal(res, err)
	}
	if err := DeleteRule(&st, ids[0]); err != nil || len(st.Targets) != 0 {
		t.Fatal(st.Targets, err)
	}
}

func TestTargetBatchRejectsPartialChanges(t *testing.T) {
	st := model.NewState()
	for i, host := range []string{"192.0.2.1", "192.0.2.2"} {
		in := mapping(1001+i, 9000).RuleIn
		in.RemoteHost = host
		if _, err := AddRule(&st, in); err != nil {
			t.Fatal(err)
		}
	}
	group := Targets(st)[0]
	for _, tc := range []struct {
		name   string
		change func(*TargetIn)
	}{
		{"duplicate", func(in *TargetIn) { in.Ports[1].ListenPort = 1001 }},
		{"other host port", func(in *TargetIn) { in.Ports[1].ListenPort = 1002 }},
		{"panel", func(in *TargetIn) { in.Ports[1].ListenPort = 8686 }},
		{"control", func(in *TargetIn) { in.Ports[1].ListenPort = 8687 }},
		{"SSH", func(in *TargetIn) { in.Ports[1].ListenPort = 22 }},
		{"port range", func(in *TargetIn) { in.Ports[1].RemotePort = 65536 }},
		{"missing protocol", func(in *TargetIn) { in.Ports[1].TCP = boolPtr(false) }},
		{"duplicate ID", func(in *TargetIn) { in.Ports[1].ID = st.Rules[0].ID }},
		{"foreign ID", func(in *TargetIn) { in.Ports[1].ID = st.Rules[1].ID }},
		{"implicit delete", func(in *TargetIn) { in.Ports[0].ID = "" }},
		{"foreign delete", func(in *TargetIn) { in.RemoveIDs = []string{st.Rules[1].ID} }},
		{"merge", func(in *TargetIn) { in.Host = "192.0.2.2" }},
		{"wildcard destination", func(in *TargetIn) { in.Host = "0.0.0.0" }},
		{"invalid entry", func(in *TargetIn) { in.EntryHost = "https://relay.example.com" }},
		{"bad alias", func(in *TargetIn) { in.Name = strings.Repeat("字", 65) }},
		{"empty", func(in *TargetIn) { in.Ports = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := model.Clone(st)
			in := &TargetIn{Host: group.Host, Ports: []PortIn{mapping(1001, 80), mapping(1003, 443)}}
			in.Ports[0].ID = st.Rules[0].ID
			tc.change(in)
			if _, err := ChangeTarget(&st, TargetChange{Host: group.Host, Revision: group.Revision, Save: in}); err == nil {
				t.Fatal("accepted invalid batch")
			}
			if !reflect.DeepEqual(st, before) {
				t.Fatal("failed request mutated state")
			}
		})
	}
}

func TestTargetBulkEnableValidatesNewPanelPort(t *testing.T) {
	st := model.NewState()
	in := &TargetIn{Host: "10.0.0.3", Ports: []PortIn{mapping(8888, 8000), mapping(8889, 8001)}}
	if _, err := ChangeTarget(&st, TargetChange{Save: in}); err != nil {
		t.Fatal(err)
	}
	set := func(enabled bool) error {
		_, err := ChangeTarget(&st, TargetChange{Host: in.Host, Revision: Targets(st)[0].Revision, Enabled: &enabled})
		return err
	}
	if err := set(false); err != nil {
		t.Fatal(err)
	}
	st.Settings.APIListen = "127.0.0.1:8889"
	if err := set(true); err == nil || st.Rules[0].Enabled || st.Rules[1].Enabled {
		t.Fatal("partially enabled a conflicting group", err)
	}
}
