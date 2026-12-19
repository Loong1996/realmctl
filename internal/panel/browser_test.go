package panel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"realmctl/internal/api"
	"realmctl/internal/engine"
	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/store"
	"realmctl/internal/supervise"
)

type browserRunner struct{}

func (browserRunner) Reconcile(spec supervise.RunSpec) supervise.RunStatus {
	return supervise.RunStatus{Running: spec.Want}
}
func (browserRunner) Stop() {}

// This optional browser test uses real panel, API, validation, rendering and
// persistence code. Never start realm, modify firewall rules or send DNS queries.
func TestPanelBrowser(t *testing.T) {
	browser := os.Getenv("REALMCTL_TEST_BROWSER")
	if browser == "" {
		t.Skip("set REALMCTL_TEST_BROWSER to chromium, chrome, webkit or firefox to run with Python Playwright")
	}
	local, remote := browserPanel(t, nil), browserPanel(t, nil)
	legacy := browserPanel(t, func(s *model.State) {
		s.Rules = []model.Rule{
			{ID: "one", Name: "网站", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 8443, RemoteHost: "10.0.0.1", RemotePort: 443, TCP: true},
			{ID: "two", Name: "文件", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 9000, RemoteHost: "10.0.0.2", RemotePort: 9000, TCP: true},
		}
		s.Targets = map[string]model.Target{
			"10.0.0.1": {EntryHost: "web.example.org"},
			"10.0.0.2": {EntryHost: "files.example.org"},
		}
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := ln.Addr().String()
	_ = ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/panel.py", local, browser, remote, address, legacy)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", browser, err, output)
	}
}

func browserPanel(t *testing.T, seed func(*model.State)) string {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Pin the preview to a known backend even on hosts without firewall tools.
	if err := st.Update(func(s *model.State) error {
		s.Settings.Firewall = "nft"
		if seed != nil {
			seed(s)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "realm"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(dir, dir, st, func(_ context.Context, host string, _ []string) ([]string, error) {
		if host == "bad.example.com" {
			return nil, errors.New("DNS 查询超时")
		}
		return []string{"192.0.2.3", "2001:db8::1"}, nil
	}, browserRunner{})
	eng.Apply = func(_ context.Context, _ firewall.Plan, backend, _ string) firewall.Status {
		return firewall.Status{Applied: true, Backend: backend}
	}
	eng.Sync(context.Background())
	service := api.New(eng)
	t.Cleanup(service.Peers.Close)
	up := httptest.NewServer(service.Handler())
	t.Cleanup(up.Close)
	target, err := url.Parse(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	direct := proxy.Director
	token := st.Snapshot().Settings.Token
	proxy.Director = func(r *http.Request) {
		direct(r)
		r.Header.Set("Authorization", "Bearer "+token)
	}
	panel := httptest.NewServer(handler("test-panel", proxy))
	t.Cleanup(panel.Close)

	return panel.URL
}
