package panel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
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
	"realmctl/internal/sshlink"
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
	addr, _ := browserNode(t, false, seed)
	return addr
}

func browserNode(t *testing.T, https bool, seed func(*model.State)) (string, *api.Server) {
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
	proxy := controlProxy(target, st.Snapshot().Settings.Token)
	panel := httptest.NewUnstartedServer(handlerWithFactors("test-panel", proxy, newFactors(dir)))
	if https {
		panel.TLS, err = (Options{HTTPS: true}).secure(dir, "127.0.0.1:8686")
		if err != nil {
			t.Fatal(err)
		}
		panel.StartTLS()
	} else {
		panel.Start()
	}
	t.Cleanup(panel.Close)

	return panel.URL, service
}

// Dedicated fleet fixture. Real state, panel authorization, mTLS and HTTP
// requests; no OS firewall changes, external DNS, SSH or traffic collection.
func fleetPanel(t *testing.T) string { addr, _ := fleetFixture(t); return addr }
func fleetFixture(t *testing.T) (string, *api.Server) {
	t.Helper()
	root, a := browserNode(t, true, func(s *model.State) {
		s.Settings.EntryHost = "hk.example.com"
		s.Allows = []model.Allow{{ID: "home", Kind: "ip", Value: "192.0.2.19", Enabled: true, Remark: "家庭网络"}, {ID: "office", Kind: "ip", Value: "198.51.100.18", Enabled: true, Remark: "办公室", Scoped: true}}
		s.Rules = []model.Rule{
			{ID: "rulea", Name: "文件同步", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 22000, RemoteHost: "jp.example.com", RemotePort: 22001, TCP: true},
			{ID: "ruleb", Name: "家庭相册", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "10.0.0.11", RemotePort: 8080, TCP: true},
			{ID: "rulec", Name: "会议", Enabled: false, ListenAddr: "0.0.0.0", ListenPort: 3478, RemoteHost: "10.0.0.17", RemotePort: 3478, UDP: true},
		}
		s.Targets = map[string]model.Target{"jp.example.com": {Name: "东京接入"}, "10.0.0.11": {Name: "家庭 NAS"}, "10.0.0.17": {Name: "会议主机"}}
	})
	for i, name := range []string{"东京中转", "杭州边缘"} {
		_, peer := browserNode(t, false, func(s *model.State) {
			s.Settings.EntryHost = []string{"jp.example.com", "hz.example.com"}[i]
			s.Allows = []model.Allow{{ID: "src", Kind: "ip", Value: "192.0.2.9", Enabled: true}}
			s.Rules = []model.Rule{{ID: "files", Name: "归档", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 22001 + i, RemoteHost: "10.9.0.1", RemotePort: 22000, TCP: true}}
		})
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := ln.Addr().String()
		ln.Close()
		if err = peer.Peers.Listen(address); err != nil {
			t.Fatal(err)
		}
		role := []string{"manage", "read"}[i]
		code, err := peer.Peers.Invite("", role)
		if err != nil {
			t.Fatal(err)
		}
		server, err := a.Peers.Connect(context.Background(), code.Code, name)
		if err != nil {
			t.Fatal(err)
		}
		if err = a.Peers.Group(server.ID, []string{"东亚", "华东"}[i]); err != nil {
			t.Fatal(err)
		}
	}
	return root, a
}
func TestQuickRoutesBrowser(t *testing.T) {
	engine := os.Getenv("REALMCTL_TEST_BROWSER")
	if engine == "" {
		t.Skip("set REALMCTL_TEST_BROWSER for quick route creation")
	}
	panel, service := fleetFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	done := make(chan struct{})
	go func() { defer close(done); service.MonitorIntegrations(ctx) }()
	defer func() { cancel(); <-done }()
	cmd := exec.CommandContext(ctx, "python3", "testdata/quick_routes.py", panel, engine)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", engine, err, out)
	}
}

func TestFleetBrowser(t *testing.T)     { fleetBrowser(t, "testdata/fleet.py") }
func TestLocalNameBrowser(t *testing.T) { fleetBrowser(t, "testdata/local_name.py") }

func fleetBrowser(t *testing.T, script string) {
	t.Helper()
	browser := os.Getenv("REALMCTL_TEST_BROWSER")
	if browser == "" {
		t.Skip("set REALMCTL_TEST_BROWSER to run Playwright")
	}
	url := fleetPanel(t)
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script, url, browser)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", browser, err, out)
	}
}

func TestIntegrationBrowser(t *testing.T) { applicationBrowser(t, "testdata/integrations.py") }

func TestGrantPresetsBrowser(t *testing.T) { applicationBrowser(t, "testdata/grant_presets.py") }

func applicationBrowser(t *testing.T, script string) {
	t.Helper()
	engine := os.Getenv("REALMCTL_TEST_BROWSER")
	if engine == "" {
		t.Skip("set REALMCTL_TEST_BROWSER to run Playwright")
	}
	panel, service := fleetFixture(t)
	external := httptest.NewUnstartedServer(nil)
	handler, err := service.IntegrationHandler("https://" + external.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	external.Config.Handler = handler
	external.StartTLS()
	t.Cleanup(external.Close)
	callback := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("authorized")) }))
	t.Cleanup(callback.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", script, panel, engine, external.URL, callback.URL)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v\n%s", engine, err, out)
	}
}

// Use the real authenticated API and two paired nodes. Keep all host
// netfilter executables out of the daemon's environment even as Linux root.
func TestTrafficBrowser(t *testing.T) {
	browser := os.Getenv("REALMCTL_TEST_BROWSER")
	if browser == "" {
		t.Skip("set REALMCTL_TEST_BROWSER for traffic workflows")
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	env := os.Environ()
	t.Setenv("PATH", t.TempDir())
	addr, _ := fleetFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, py, "testdata/traffic.py", addr, browser)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v\n%s", browser, err, out)
	}
}

func TestUpdateBrowser(t *testing.T) {
	browser := os.Getenv("REALMCTL_TEST_BROWSER")
	if browser == "" {
		t.Skip("set REALMCTL_TEST_BROWSER for the update review and reload mode")
	}
	url := fleetPanel(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "testdata/updates.py", url, browser)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", browser, err, out)
	}
}

// A private HTTPS panel, a distinct HTTPS public API, two pinned peers and
// the standard RFC 4226 test key. No real credentials or external probes.
func TestWorkBrowser(t *testing.T) {
	engine := os.Getenv("REALMCTL_TEST_BROWSER")
	if engine == "" {
		t.Skip("set REALMCTL_TEST_BROWSER for path and proposal workflows")
	}
	panel, service := fleetFixture(t)
	dir := service.Engine.DataDir
	if err := sshlink.UpdateInventory(dir, []string{"edge-lab", "ix-lab"}, false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(factorFolder(dir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeFactors(dir, map[string]Factor{"owner": {Secret: "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"}}); err != nil {
		t.Fatal(err)
	}
	external := httptest.NewUnstartedServer(nil)
	handler, err := service.IntegrationHandler("https://" + external.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	external.Config.Handler = handler
	external.StartTLS()
	t.Cleanup(external.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	done := make(chan struct{})
	go func() { defer close(done); service.MonitorIntegrations(ctx) }()
	defer func() { cancel(); <-done }()
	cmd := exec.CommandContext(ctx, "python3", "testdata/work.py", panel, engine, external.URL)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", engine, err, output)
	}
}

// Exercise an isolated manager, a writable peer and a read-only peer over
// real loopback HTTP and peer TLS with a disposable SSH login.
func TestServerJourneyBrowser(t *testing.T) {
	browser := os.Getenv("REALMCTL_TEST_BROWSER")
	if browser == "" {
		t.Skip("set REALMCTL_TEST_BROWSER to run Playwright")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	port, pin := browserSSH(t)
	cmd := exec.CommandContext(ctx, "python3", "testdata/server_journey.py", fleetPanel(t), browser, port, pin)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", browser, err, out)
	}
}
