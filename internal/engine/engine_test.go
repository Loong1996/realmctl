package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/store"
	"realmctl/internal/supervise"
)

type fakeRun struct {
	last supervise.RunSpec
}

func (f *fakeRun) Reconcile(spec supervise.RunSpec) supervise.RunStatus {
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
		if _, err := ops.AddAllow(state, ops.AllowIn{Kind: "port", Value: "443"}); err != nil {
			return err
		}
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
