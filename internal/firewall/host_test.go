package firewall

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeExec records commands instead of running them.
type fakeExec struct {
	calls []string
	reply func(line string) (string, error)
}

func (f *fakeExec) install(t *testing.T) {
	t.Helper()
	oldExec, oldLook := execCmd, look
	t.Cleanup(func() { execCmd, look = oldExec, oldLook })
	look = func(name string) string { return "/usr/sbin/" + name }
	execCmd = func(ctx context.Context, timeout time.Duration, stdin, name string, args ...string) (string, error) {
		line := strings.TrimPrefix(name, "/usr/sbin/") + " " + strings.Join(args, " ")
		if stdin != "" {
			line += " <<" + strings.ReplaceAll(strings.TrimSpace(stdin), "\n", "|")
		}
		f.calls = append(f.calls, line)
		if f.reply != nil {
			return f.reply(line)
		}
		return "", nil
	}
}

func (f *fakeExec) matching(part string) []string {
	var out []string
	for _, call := range f.calls {
		if strings.Contains(call, part) {
			out = append(out, call)
		}
	}
	return out
}

func firewalldOnly(line string) (string, error) {
	switch {
	case strings.HasPrefix(line, "firewall-cmd --state"):
		return "running\n", nil
	case strings.HasPrefix(line, "ufw status"):
		return "Status: inactive\n", nil
	}
	return "success\n", nil
}

func TestHostFirewallOpensOnlyAllowedSourcesAndOnlyChanges(t *testing.T) {
	dir := t.TempDir()
	f := &fakeExec{reply: firewalldOnly}
	f.install(t)
	ctx := context.Background()
	plan := Plan{V4: []string{"198.51.100.7"}, Ports: []Port{{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}}}
	rule := `rule family="ipv4" source address="198.51.100.7" port port="443" protocol="tcp" accept`

	if err := openHostFirewall(ctx, dir, plan); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("--add-port")) != 0 {
		t.Fatalf("port opened for every source: %v", f.calls)
	}
	adds := f.matching("--add-rich-rule=" + rule)
	if len(adds) != 2 || !strings.Contains(adds[1], "--permanent") {
		t.Fatalf("want runtime and permanent rich rule, got %v", f.calls)
	}

	f.calls = nil
	if err := openHostFirewall(ctx, dir, plan); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("rich-rule")) != 0 {
		t.Fatalf("unchanged plan should not call firewall-cmd again: %v", f.calls)
	}

	f.calls = nil
	plan.V4 = []string{"198.51.100.8"}
	if err := openHostFirewall(ctx, dir, plan); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("--remove-rich-rule="+rule)) != 2 || len(f.matching(`--add-rich-rule=rule family="ipv4" source address="198.51.100.8"`)) != 2 {
		t.Fatalf("source change: %v", f.calls)
	}

	f.calls = nil
	if err := releaseHostPorts(ctx, dir); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("--remove-rich-rule=")) != 2 {
		t.Fatalf("release: %v", f.calls)
	}
	if _, err := os.Stat(filepath.Join(dir, hostFile)); !os.IsNotExist(err) {
		t.Fatalf("state file should be gone: %v", err)
	}
}

func TestLegacyOpenPortsWaitForEveryBackend(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, legacyFile)
	if err := os.WriteFile(path, []byte(`[{"port":443,"tcp":true,"udp":false}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeExec{reply: firewalldOnly}
	f.install(t)
	plan := Plan{Ports: []Port{{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}}}
	if err := openHostFirewall(context.Background(), dir, plan); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("--remove-port=443/tcp")) != 2 {
		t.Fatalf("legacy firewalld port not removed: %v", f.calls)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("pending UFW migration was lost: %v", err)
	}

	f.calls = nil
	f.reply = func(line string) (string, error) {
		switch {
		case strings.HasPrefix(line, "firewall-cmd --state"):
			return "not running\n", nil
		case strings.HasPrefix(line, "ufw status"):
			return "Status: active\n", nil
		default:
			return "success\n", nil
		}
	}
	if err := openHostFirewall(context.Background(), dir, plan); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("ufw delete allow 443/tcp")) != 1 {
		t.Fatalf("legacy UFW port not removed: %v", f.calls)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("legacy file kept after both backends were cleaned")
	}
}

func TestHostFirewallStatusIsExact(t *testing.T) {
	f := &fakeExec{}
	f.install(t)
	f.reply = func(line string) (string, error) {
		if strings.HasPrefix(line, "firewall-cmd --state") {
			return "not running\n", nil
		}
		return "Status: inactive\n", nil
	}
	if firewalldRunning(context.Background()) || ufwActive(context.Background()) {
		t.Fatalf("inactive statuses accepted: %v", f.calls)
	}
}

func TestFirewallCmdErrors(t *testing.T) {
	cases := []struct {
		out    string
		failed bool
		want   string
	}{
		{"success\n", false, ""},
		{"Warning: ALREADY_ENABLED: rule\nsuccess\n", false, ""},
		{"Warning: NOT_ENABLED: rule\nError: INVALID_RULE: bad\n", false, "Error: INVALID_RULE: bad"},
		{"Warning: UNKNOWN: bad\n", true, "Warning: UNKNOWN: bad"},
		{"FirewallD is not running\n", true, "FirewallD is not running"},
	}
	for _, c := range cases {
		if got := firewallCmdErrors(c.out, c.failed); got != c.want {
			t.Errorf("firewallCmdErrors(%q, %v) = %q, want %q", c.out, c.failed, got, c.want)
		}
	}
}

func TestCorruptHostStateIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, hostFile)
	bad := []byte("{broken\n")
	if err := os.WriteFile(path, bad, 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeExec{reply: firewalldOnly}
	f.install(t)
	plan := Plan{V4: []string{"198.51.100.7"}, Ports: []Port{{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}}}
	if err := openHostFirewall(context.Background(), dir, plan); err == nil {
		t.Fatal("corrupt state should stop host firewall sync")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(bad) {
		t.Fatalf("corrupt state was overwritten: %q", got)
	}
	if len(f.matching("--add-rich-rule")) != 0 {
		t.Fatalf("rules changed without usable state: %v", f.calls)
	}
}

func TestUFWIPv6SkipIsRetried(t *testing.T) {
	f := &fakeExec{}
	f.install(t)
	attempts := 0
	f.reply = func(line string) (string, error) {
		if strings.HasPrefix(line, "ufw allow ") {
			attempts++
			if attempts == 1 {
				return "IPv6 is disabled", fmt.Errorf("exit 1")
			}
		}
		return "", nil
	}
	rule := "from 2001:db8::7 to any port 443 proto tcp"
	applied, err := syncUFW(context.Background(), nil, []string{rule})
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 0 {
		t.Fatalf("skipped rule recorded as applied: %v", applied)
	}
	applied, err = syncUFW(context.Background(), applied, []string{rule})
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || attempts != 2 {
		t.Fatalf("rule was not retried: applied=%v attempts=%d", applied, attempts)
	}
}

func TestReleaseRetriesRecordedInactiveHostFirewall(t *testing.T) {
	dir := t.TempDir()
	state := `{"firewalld":["rule-a"],"ufw":["from 198.51.100.7 to any port 443 proto tcp"]}`
	if err := os.WriteFile(filepath.Join(dir, hostFile), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	f := &fakeExec{}
	f.install(t)
	f.reply = func(line string) (string, error) {
		switch {
		case strings.HasPrefix(line, "firewall-cmd --state"):
			return "not running\n", nil
		case strings.HasPrefix(line, "ufw status"):
			return "Status: inactive\n", nil
		default:
			return "success\n", nil
		}
	}
	if err := releaseHostPorts(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	removes := f.matching("--remove-rich-rule=rule-a")
	if len(removes) != 1 || !strings.Contains(removes[0], "--permanent") || len(f.matching("ufw delete allow")) != 1 {
		t.Fatalf("inactive recorded backends not cleaned: %v", f.calls)
	}
	if _, err := os.Stat(filepath.Join(dir, hostFile)); !os.IsNotExist(err) {
		t.Fatalf("state file kept: %v", err)
	}
}

func TestClearExceptIgnoresUnsupportedNFT(t *testing.T) {
	f := &fakeExec{}
	f.install(t)
	f.reply = func(line string) (string, error) {
		if strings.HasPrefix(line, "nft delete table") {
			return "Operation not supported", fmt.Errorf("exit 1")
		}
		return "", nil
	}
	if err := ClearExcept(context.Background(), "iptables"); err != nil {
		t.Fatal(err)
	}
}

func TestIPTablesFillsChainBeforeJump(t *testing.T) {
	f := &fakeExec{}
	f.install(t)
	plan := Plan{V4: []string{"198.51.100.7"}, Ports: []Port{{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}}}
	if err := applyFamily(context.Background(), "iptables", plan, false, plan.V4); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(f.calls, "\n")
	create := strings.Index(joined, "iptables -N REALMCTL")
	restore := strings.Index(joined, "iptables-restore --noflush")
	jump := strings.Index(joined, "iptables -C INPUT -j REALMCTL")
	if create < 0 || restore < create || jump < restore {
		t.Fatalf("unsafe install order:\n%s", joined)
	}
}

func TestIPTablesRestoreFailureLeavesNoNewJump(t *testing.T) {
	f := &fakeExec{}
	f.install(t)
	f.reply = func(line string) (string, error) {
		if strings.HasPrefix(line, "iptables-restore ") {
			return "bad restore", fmt.Errorf("exit 1")
		}
		return "", nil
	}
	plan := Plan{Ports: []Port{{Proto: "tcp", Port: 443, Addr: "0.0.0.0"}}}
	if err := applyFamily(context.Background(), "iptables", plan, false, nil); err == nil {
		t.Fatal("restore failure should be reported")
	}
	if len(f.matching("INPUT -j REALMCTL")) != 0 {
		t.Fatalf("jump installed after failed restore: %v", f.calls)
	}
}

func TestIPSetSwapKeepsLiveSetFull(t *testing.T) {
	f := &fakeExec{}
	f.install(t)
	if err := loadSet(context.Background(), "/usr/sbin/ipset", "realmctl4", "inet", []string{"1.2.3.4", "1.2.3.4/32"}); err != nil {
		t.Fatal(err)
	}
	if len(f.matching("flush realmctl4")) != 0 || len(f.matching("add realmctl4 ")) != 0 {
		t.Fatalf("live set touched directly: %v", f.calls)
	}
	want := []string{
		"ipset create realmctl4 hash:net family inet -exist",
		"ipset destroy realmctl4-new",
		"ipset restore -exist <<create realmctl4-new hash:net family inet|add realmctl4-new 1.2.3.4|add realmctl4-new 1.2.3.4/32",
		"ipset swap realmctl4-new realmctl4",
		"ipset destroy realmctl4-new",
	}
	if strings.Join(f.calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s", strings.Join(f.calls, "\n"))
	}
}

func TestIPSetAcceptsZeroPrefixInBothFamilies(t *testing.T) {
	for _, tc := range []struct {
		family, all, narrow, low, high string
	}{
		{"inet", "0.0.0.0/0", "192.0.2.1", "0.0.0.0/1", "128.0.0.0/1"},
		{"inet6", "::/0", "2001:db8::1", "::/1", "8000::/1"},
	} {
		t.Run(tc.family, func(t *testing.T) {
			f := &fakeExec{}
			f.install(t)
			elems := []string{tc.narrow, tc.all}
			if err := loadSet(context.Background(), "/usr/sbin/ipset", "test", tc.family, elems); err != nil {
				t.Fatal(err)
			}
			restore := strings.Join(f.matching("restore -exist"), "\n")
			for _, script := range []string{restore, setScript("test", tc.family, elems)} {
				if strings.Count(script, "add test-new ") != 2 ||
					!strings.Contains(script, "add test-new "+tc.low) ||
					!strings.Contains(script, "add test-new "+tc.high) {
					t.Fatalf("incorrect representation of %s: %s", tc.all, script)
				}
			}
			if elems[0] != tc.narrow || elems[1] != tc.all {
				t.Fatalf("mutated source plan: %v", elems)
			}
		})
	}
}
