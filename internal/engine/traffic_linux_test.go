package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/firewall"
	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/store"
)

func TestMeterTransitionsDoNotWaitForDNSOrKeepOverLimitListener(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "realm"), nil, 0700); err != nil {
		t.Fatal(err)
	}
	r := model.Rule{ID: "one", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 8443, RemoteHost: "192.0.2.1", RemotePort: 443, TCP: true}
	other := r
	other.ID = "two"
	other.ListenPort = 8444
	if err = st.Update(func(s *model.State) error {
		s.Settings.Firewall = "nft"
		s.Rules = []model.Rule{r, other}
		s.Allows = []model.Allow{{Kind: "domain", Value: "client.example", Enabled: true, ID: "test"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	run := &fakeRun{}
	calls := 0
	e := New(dir, dir, st, func(context.Context, string, []string) ([]string, error) {
		calls++
		return []string{"192.0.2.32"}, nil
	}, run)
	e.Apply = nil
	e.Sync(ctx)
	if !run.last.Want || calls != 1 {
		t.Fatal(run, calls)
	}
	seed := fmt.Sprintf(`{"total":{},"monthly":{},"daily":{"%s":{"@port/8443":{"rx":1001}}}}`, time.Now().Format("2006-01-02"))
	if err = os.WriteFile(filepath.Join(dir, "traffic.json"), []byte(seed), 0600); err != nil {
		t.Fatal(err)
	}
	e.Traffic = meter.New(dir)
	if err = st.Update(func(s *model.State) error {
		s.Settings.Metering = true
		s.Traffic = &model.TrafficPolicy{Quotas: []model.Quota{{Scope: "port", Ref: "8443", Bytes: 1000, Side: "client", Direction: "rx", ResetDay: 1, Action: "pause", Warn: 80}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	e.Apply = func(context.Context, firewall.Plan, string, string) firewall.Status {
		return firewall.Status{Error: "simulated failure"}
	}
	e.SampleTraffic(ctx)
	if run.last.Want || calls != 1 || e.Status().FirewallError == "" || !e.retryTraffic {
		t.Fatal("unsafe fallback or unnecessary DNS refresh", run, calls)
	}
	e.Apply = nil
	e.SampleTraffic(ctx)
	cfg, err := os.ReadFile(filepath.Join(dir, "realm.toml"))
	if err != nil || e.retryTraffic || !run.last.Want || strings.Contains(string(cfg), ":8443") || !strings.Contains(string(cfg), ":8444") {
		t.Fatal(run, string(cfg), err)
	}
	if !st.Snapshot().Rules[0].Enabled {
		t.Fatal("changed saved switch")
	}
	if err = st.Update(func(s *model.State) error { s.Traffic = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	e.SampleTraffic(ctx)
	cfg, err = os.ReadFile(filepath.Join(dir, "realm.toml"))
	if err != nil || calls != 1 || !strings.Contains(string(cfg), ":8443") {
		t.Fatal(calls, string(cfg), err)
	}
}
