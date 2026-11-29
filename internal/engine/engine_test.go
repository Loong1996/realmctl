package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/store"
	"realmctl/internal/supervise"
)

type fakeRun struct {
	last  supervise.RunSpec
	calls int
}

func (f *fakeRun) Reconcile(spec supervise.RunSpec) supervise.RunStatus {
	f.calls++
	f.last = spec
	if !spec.Want {
		return supervise.RunStatus{}
	}
	if _, err := os.Stat(spec.Bin); err != nil {
		return supervise.RunStatus{Error: "找不到 realm：" + spec.Bin}
	}
	return supervise.RunStatus{Running: true, PID: 7}
}

func (f *fakeRun) Stop() {}

func TestSyncPutsDomainOnFirewallOnly(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(state *model.State) error {
		if _, err := ops.AddAllow(state, ops.AllowIn{Kind: "domain", Value: "home.example.com"}); err != nil {
			return err
		}
		tcp, udp := true, true
		_, err := ops.AddRule(state, ops.RuleIn{
			ListenAddr: "0.0.0.0", ListenPort: 443,
			RemoteHost: "land.example.com", RemotePort: 8443,
			TCP: &tcp, UDP: &udp,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var got firewall.Plan
	run := &fakeRun{}
	eng := New(dir, dir, st, func(ctx context.Context, host string, servers []string) ([]string, error) {
		if host == "home.example.com" {
			return []string{"198.51.100.10"}, nil
		}
		return nil, nil
	}, run)
	eng.Apply = func(ctx context.Context, plan firewall.Plan, backend, dataDir string) firewall.Status {
		got = plan
		return firewall.Status{Applied: true, Backend: "nft"}
	}
	res := eng.Sync(context.Background())
	if res.FirewallError != "" {
		t.Fatal(res.FirewallError)
	}
	found := false
	for _, ip := range got.V4 {
		if ip == "198.51.100.10" {
			found = true
		}
	}
	if !found {
		t.Fatalf("firewall sources = %v", got.V4)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "realm.toml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if strings.Contains(text, "198.51.100.10") {
		t.Fatalf("source ip written into realm config:\n%s", text)
	}
	if !strings.Contains(text, "land.example.com:8443") {
		t.Fatalf("remote missing:\n%s", text)
	}
	if !run.last.Want {
		t.Fatal("realm should be started")
	}
}

func TestFirewallBeforeRealmAndBinInSignature(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	binA := filepath.Join(dir, "realm-a")
	binB := filepath.Join(dir, "realm-b")
	for _, path := range []string{binA, binB} {
		if err := os.WriteFile(path, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Update(func(state *model.State) error {
		state.Settings.RealmBin = binA
		_, err := ops.AddRule(state, ops.RuleIn{
			ListenAddr: "0.0.0.0", ListenPort: 443,
			RemoteHost: "203.0.113.8", RemotePort: 8443,
			TCP: boolPtr(true), UDP: boolPtr(false),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var order []string
	run := &fakeRun{}
	eng := New(dir, dir, st, nil, &orderRun{fakeRun: run, order: &order})
	eng.Apply = func(ctx context.Context, plan firewall.Plan, backend, dataDir string) firewall.Status {
		order = append(order, "fw")
		return firewall.Status{Applied: true, Backend: "nft"}
	}
	if res := eng.Sync(context.Background()); res.RealmError != "" || res.FirewallError != "" {
		t.Fatal(res)
	}
	if len(order) < 2 || order[0] != "fw" || order[1] != "realm" {
		t.Fatalf("order %v", order)
	}
	sigA := run.last.Signature
	if err := st.Update(func(state *model.State) error {
		state.Settings.RealmBin = binB
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	order = nil
	if res := eng.Sync(context.Background()); res.RealmError != "" {
		t.Fatal(res)
	}
	if run.last.Signature == sigA {
		t.Fatal("realm path change did not change the process signature")
	}
}

func TestCoverPlanPreservesAddressScopedPorts(t *testing.T) {
	prev := firewall.Plan{Ports: []firewall.Port{{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}}}
	next := firewall.Plan{Ports: []firewall.Port{{Proto: "tcp", Port: 443, Addr: "203.0.113.7"}}}
	cover := coverPlan(prev, next)
	if len(cover.Ports) != 2 || cover.Idle {
		t.Fatalf("cover plan = %+v", cover)
	}
	if samePorts(cover, next) {
		t.Fatal("address-scope change was treated as the same ports")
	}
}

func TestFailedDNSKeepsLastAddresses(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := model.Stamp(time.Now().Add(-time.Hour))
	if err := st.Update(func(state *model.State) error {
		item, err := ops.AddAllow(state, ops.AllowIn{Kind: "domain", Value: "home.example.com"})
		if err != nil {
			return err
		}
		for i := range state.Allows {
			if state.Allows[i].ID == item.ID {
				state.Allows[i].Resolved = []string{"198.51.100.10"}
				state.Allows[i].ResolvedAt = old
			}
		}
		_, err = ops.AddRule(state, ops.RuleIn{
			ListenAddr: "0.0.0.0", ListenPort: 443,
			RemoteHost: "203.0.113.8", RemotePort: 1,
			TCP: boolPtr(true), UDP: boolPtr(false),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	fail := true
	eng := New(dir, dir, st, func(context.Context, string, []string) ([]string, error) {
		if fail {
			return nil, os.ErrDeadlineExceeded
		}
		return []string{"198.51.100.20"}, nil
	}, &fakeRun{})
	eng.Apply = func(context.Context, firewall.Plan, string, string) firewall.Status {
		return firewall.Status{Applied: true, Backend: "nft"}
	}
	res := eng.Sync(context.Background())
	snap := st.Snapshot()
	if len(snap.Allows) != 1 || len(snap.Allows[0].Resolved) != 1 || snap.Allows[0].Resolved[0] != "198.51.100.10" {
		t.Fatalf("last addresses dropped: %+v", snap.Allows)
	}
	if snap.Allows[0].ResolvedAt != old {
		t.Fatalf("failed lookup refreshed the timestamp: %s", snap.Allows[0].ResolvedAt)
	}
	found := false
	for _, warn := range res.Warnings {
		if strings.Contains(warn, "还在放行") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings %v", res.Warnings)
	}

	fail = false
	res = eng.Sync(context.Background())
	snap = st.Snapshot()
	if len(snap.Allows[0].Resolved) != 1 || snap.Allows[0].Resolved[0] != "198.51.100.20" || snap.Allows[0].ResolveError != "" {
		t.Fatalf("successful lookup did not replace addresses: %+v", snap.Allows[0])
	}
	for _, warn := range res.Warnings {
		if strings.Contains(warn, "解析失败") {
			t.Fatalf("warning after success: %s", warn)
		}
	}
}

type orderRun struct {
	*fakeRun
	order *[]string
}

func (o *orderRun) Reconcile(spec supervise.RunSpec) supervise.RunStatus {
	*o.order = append(*o.order, "realm")
	return o.fakeRun.Reconcile(spec)
}

func boolPtr(v bool) *bool { return &v }
