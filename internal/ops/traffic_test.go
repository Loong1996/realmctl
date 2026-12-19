package ops

import (
	"errors"
	"testing"

	"realmctl/internal/model"
)

func TestTrafficPolicyRevisionAndValidation(t *testing.T) {
	st := model.NewState()
	rev := TrafficRevision(st)
	good := model.Quota{Scope: "target", Ref: "Edge.EXAMPLE", Bytes: 1 << 30, Side: "upstream", Direction: "both", ResetDay: 31, Warn: 85, Action: "pause"}
	for _, bad := range []model.TrafficPolicy{
		{Backend: "command"}, {Interfaces: []string{"lo"}}, {Interfaces: []string{"eth0", "eth0"}}, {Interfaces: []string{"eth0\n"}}, {Interfaces: []string{"eth0"}, ExcludeVirtual: true},
		{Quotas: []model.Quota{good, good}},
	} {
		if SetTraffic(&st, bad, true, rev) == nil || TrafficRevision(st) != rev {
			t.Fatal(bad)
		}
	}
	for _, change := range []func(*model.Quota){
		func(q *model.Quota) { q.Bytes = 0 }, func(q *model.Quota) { q.Warn = 101 }, func(q *model.Quota) { q.ResetDay = 32 }, func(q *model.Quota) { q.Scope = "rule" }, func(q *model.Quota) { q.Action = "shell" }, func(q *model.Quota) { q.Side = "host" }, func(q *model.Quota) { q.Ref = "a:2" }, func(q *model.Quota) { q.Direction = "in" },
	} {
		q := good
		change(&q)
		if SetTraffic(&st, model.TrafficPolicy{Quotas: []model.Quota{q}}, true, rev) == nil {
			t.Fatal(q)
		}
	}
	cfg := model.TrafficPolicy{Backend: "auto", Interfaces: []string{"eth1", "eth0"}, Quotas: []model.Quota{good}}
	if err := SetTraffic(&st, cfg, false, rev); err == nil {
		t.Fatal("disabled meter accepted")
	}
	if err := SetTraffic(&st, cfg, true, rev); err != nil {
		t.Fatal(err)
	}
	if st.Traffic.Quotas[0].Ref != "edge.example" || st.Traffic.Interfaces[0] != "eth0" {
		t.Fatal(st.Traffic)
	}
	if err := SetTraffic(&st, cfg, true, rev); !errors.Is(err, ErrConflict) {
		t.Fatal("stale mutation", err)
	}
	off := false
	if _, err := UpdateSettings(&st, SettingsIn{Metering: &off}); err == nil || !st.Settings.Metering {
		t.Fatal("disabled without removing a quota")
	}
	clone := model.Clone(st)
	clone.Traffic.Quotas[0].Bytes = 2
	if clone.Traffic.Quotas[0].Bytes == st.Traffic.Quotas[0].Bytes || ConfigRevision(clone) != ConfigRevision(st) || TrafficRevision(clone) == TrafficRevision(st) {
		t.Fatal("incorrect attribution")
	}
}
