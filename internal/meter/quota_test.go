package meter

import (
	"testing"
	"time"

	"realmctl/internal/model"
)

func TestMonthlyQuotaCycles(t *testing.T) {
	for _, row := range []struct {
		now        string
		day        int
		start, end string
	}{
		{"2024-02-28", 31, "2024-01-31", "2024-02-29"},
		{"2024-02-29", 31, "2024-02-29", "2024-03-31"},
		{"2025-03-30", 31, "2025-02-28", "2025-03-31"},
		{"2026-01-01", 15, "2025-12-15", "2026-01-15"},
		{"2026-12-13", 1, "2026-12-01", "2027-01-01"},
	} {
		now, err := time.ParseInLocation("2006-01-02", row.now, time.FixedZone("CST", 8*3600))
		if err != nil {
			t.Fatal(err)
		}
		start, end := cycle(now, row.day)
		if start.Format("2006-01-02") != row.start || end.Format("2006-01-02") != row.end || start.Location() != now.Location() {
			t.Fatal(row, start, end)
		}
	}
}

func TestOverlappingQuotasAndManualDisabledState(t *testing.T) {
	c := New(t.TempDir())
	first := sampleRule()
	other := first
	other.ID = "b"
	other.ListenPort = 8401
	second := first
	second.ID = "c"
	second.ListenPort = 8402
	second.RemoteHost = "192.0.2.10"
	st := model.NewState()
	st.Rules = []model.Rule{first, other, second}
	q := model.Quota{Scope: "port", Ref: "8400", Bytes: 100, Direction: "tx", Side: "client", Warn: 80, ResetDay: 15, Action: "pause"}
	target := q
	target.Scope = "target"
	target.Ref = first.RemoteHost
	target.Side = "combined"
	target.Direction = "both"
	server := q
	server.Scope = "server"
	server.Ref = ""
	server.Side = "host"
	server.Action = "warn"
	st.Traffic = &model.TrafficPolicy{Quotas: []model.Quota{q, target, server}}
	start := time.Date(2026, 7, 15, 0, 0, 0, 0, time.Local)
	port := bucket("port", "8400")
	host := bucket("target", first.RemoteHost)
	c.record(start.Add(-time.Second), port, Bytes{0, 999}, true)
	c.record(start, port, Bytes{1000, 80}, true)
	c.record(start, host, Bytes{30, 10}, true)
	c.record(start, leg(host, true), Bytes{55, 5}, true)
	c.record(start, "", Bytes{0, 1000}, true)
	usages := c.usage(start, st, newPlan(), true)
	if usages[0].Status != "warning" || usages[0].Used != 80 || usages[0].Paused || !usages[1].Paused || usages[1].Used != 100 || usages[2].Paused {
		t.Fatal(usages)
	}
	c.record(start, port, Bytes{0, 20}, true)
	usages = c.usage(start, st, newPlan(), false)
	if !usages[0].Paused || !usages[0].Incomplete {
		t.Fatal(usages)
	}
	active := Effective(st, Live{Quotas: usages})
	if active.Rules[0].Enabled || active.Rules[1].Enabled || !active.Rules[2].Enabled || !st.Rules[0].Enabled {
		t.Fatal(active.Rules)
	}
	st.Rules[1].Enabled = false
	usages = c.usage(start.AddDate(0, 1, 0), st, newPlan(), true)
	active = Effective(st, Live{Quotas: usages})
	if !active.Rules[0].Enabled || active.Rules[1].Enabled || usages[0].Used != 0 || usages[1].Paused {
		t.Fatal(usages)
	}
	st.Rules[1].Enabled = true
	st.Traffic.Quotas[0].Side = "upstream"
	usages = c.usage(start, st, buildPlan(st.Rules, nil), true)
	if !usages[0].Incomplete || usages[1].Incomplete {
		t.Fatal(usages)
	}
}

func TestGapsSurviveRecoveryAndExpireFromCycle(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.Local)
	st := model.NewState()
	st.Settings.Metering = true
	r := sampleRule()
	other := r
	other.ID = "second"
	other.ListenPort = 8500
	st.Rules = []model.Rule{r, other}
	st.Traffic = &model.TrafficPolicy{Quotas: []model.Quota{{Scope: "port", Ref: "8400", Side: "upstream", Direction: "both", ResetDay: 1, Warn: 80, Bytes: 90, Action: "pause"}}}
	c := New(t.TempDir())
	c.noteGaps(now, st, buildPlan(st.Rules, nil), true)
	if err := c.persist(); err != nil {
		t.Fatal(err)
	}
	c = New(c.dir)
	if len(c.Series("port", "8400", "combined").IncompleteDays) != 1 ||
		len(c.Series("rule", r.ID, "client").IncompleteDays) != 0 ||
		len(c.Series("server", "all", "upstream").IncompleteDays) != 0 ||
		len(c.Series("target", r.RemoteHost, "combined").IncompleteDays) != 0 {
		t.Fatal(c.data.Gaps)
	}
	st.Rules = []model.Rule{r}
	recovered := buildPlan(st.Rules, nil)
	q := c.usage(now.Add(24*time.Hour), st, recovered, true)[0]
	if !q.Incomplete || q.Paused {
		t.Fatal(q)
	}
	q = c.usage(now.AddDate(0, 1, 0), st, recovered, true)[0]
	if q.Incomplete || q.Paused {
		t.Fatal(q)
	}
	c.nicIssue = true
	for i := 0; i < 120; i++ {
		c.noteGaps(now.AddDate(0, 0, i), st, recovered, false)
	}
	if len(c.data.Gaps) != 93 || len(c.Series("server", "all", "host").IncompleteDays) != 93 {
		t.Fatal(len(c.data.Gaps))
	}
}
