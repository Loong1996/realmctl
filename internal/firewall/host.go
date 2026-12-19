package firewall

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	hostFile     = "host-firewall.json"
	legacyFile   = "opened-ports.json"
	batchTimeout = 90 * time.Second
)

// hostState records what realmctl added to firewalld / ufw, so exactly that
// can be taken back out later.
type hostState struct {
	Firewalld []string `json:"firewalld"`
	UFW       []string `json:"ufw"`
}

// legacyState tracks which backends still need the broad port openings made by
// older releases removed. A backend may be inactive during an upgrade and come
// back later, so the migration cannot be considered done after cleaning only
// the currently active one.
type legacyState struct {
	Firewalld []string `json:"firewalld"`
	UFW       []string `json:"ufw"`
}

type legacyPort struct {
	Port int  `json:"port"`
	TCP  bool `json:"tcp"`
	UDP  bool `json:"udp"`
}

// grant lets one allowed source reach one forwarded port through the host firewall.
type grant struct {
	Source string
	Dest   string
	Proto  string
	Port   int
}

// grantsOf gives each allowed source its own opening per forwarded port.
// Only allowed sources get through firewalld/ufw, so if realmctl's own filter
// is removed from outside, the host firewall still keeps everyone else out.
func grantsOf(plan Plan) []grant {
	var out []grant
	for _, p := range UnionPorts(plan.Ports, nil) {
		dest := p.Addr
		if wildcard(dest) {
			dest = ""
		}
		sources := plan.SourcesFor(p.Port)
		if family(p.Addr) == "4" {
			for _, src := range sources.V4 {
				out = append(out, grant{Source: src, Dest: dest, Proto: p.Proto, Port: p.Port})
			}
		} else {
			for _, src := range sources.V6 {
				out = append(out, grant{Source: src, Dest: dest, Proto: p.Proto, Port: p.Port})
			}
		}
	}
	return out
}

func (g grant) rich() string {
	fam := "ipv4"
	if strings.Contains(g.Source, ":") {
		fam = "ipv6"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `rule family="%s" source address="%s"`, fam, g.Source)
	if g.Dest != "" {
		fmt.Fprintf(&b, ` destination address="%s"`, g.Dest)
	}
	fmt.Fprintf(&b, ` port port="%d" protocol="%s" accept`, g.Port, g.Proto)
	return b.String()
}

func (g grant) ufw() string {
	to := "any"
	if g.Dest != "" {
		to = g.Dest
	}
	return fmt.Sprintf("from %s to %s port %d proto %s", g.Source, to, g.Port, g.Proto)
}

func openHostFirewall(ctx context.Context, dataDir string, plan Plan) error {
	fw := firewalldRunning(ctx)
	uw := ufwActive(ctx)
	if !fw && !uw {
		return nil
	}
	if err := dropLegacy(ctx, dataDir, fw, uw, false); err != nil {
		return err
	}
	return syncHost(ctx, dataDir, fw, uw, grantsOf(plan), false)
}

func releaseHostPorts(ctx context.Context, dataDir string) error {
	fw := firewalldRunning(ctx)
	uw := ufwActive(ctx)
	if err := dropLegacy(ctx, dataDir, fw, uw, true); err != nil {
		return err
	}
	return syncHost(ctx, dataDir, fw, uw, nil, true)
}

// syncHost changes only what differs from the recorded state, so a sync with
// nothing new runs no firewall-cmd / ufw at all.
func syncHost(ctx context.Context, dataDir string, fw, uw bool, want []grant, release bool) error {
	prev, err := loadHost(dataDir)
	if err != nil {
		return err
	}
	if release {
		// During shutdown/uninstall, a backend may be installed but inactive. Its
		// persistent rules still need removing before its state can be forgotten.
		fw = fw || len(prev.Firewalld) > 0
		uw = uw || len(prev.UFW) > 0
	}
	next := prev
	if fw {
		var rules []string
		for _, g := range want {
			rules = append(rules, g.rich())
		}
		next.Firewalld, err = syncFirewalld(ctx, prev.Firewalld, sortedUnique(rules))
	}
	if err == nil && uw {
		var rules []string
		for _, g := range want {
			rules = append(rules, g.ufw())
		}
		next.UFW, err = syncUFW(ctx, prev.UFW, sortedUnique(rules))
	}
	if saveErr := saveHost(dataDir, next); saveErr != nil && err == nil {
		err = saveErr
	}
	return err
}

func syncFirewalld(ctx context.Context, prev, want []string) ([]string, error) {
	bin := look("firewall-cmd")
	if bin == "" {
		return prev, fmt.Errorf("没有找到 firewall-cmd")
	}
	applied := prev
	if del := minus(prev, want); len(del) > 0 {
		if err := firewallRemove(ctx, bin, "--remove-rich-rule=", del, firewalldRunning(ctx)); err != nil {
			return applied, fmt.Errorf("firewalld：%w", err)
		}
		applied = minus(applied, del)
	}
	if add := minus(want, prev); len(add) > 0 {
		if err := firewallCmd(ctx, bin, "--add-rich-rule=", add); err != nil {
			return applied, fmt.Errorf("firewalld：%w", err)
		}
		applied = union(applied, add)
	}
	return applied, nil
}

// firewallCmd applies items to the running and permanent configs. A retry
// tolerates ALREADY_ENABLED / NOT_ENABLED if only one copy changed before an error.
func firewallCmd(ctx context.Context, bin, flag string, items []string) error {
	args := make([]string, 0, len(items))
	for _, item := range items {
		args = append(args, flag+item)
	}
	for _, prefix := range [][]string{nil, {"--permanent"}} {
		all := append(append([]string{}, prefix...), args...)
		out, err := execCmd(ctx, batchTimeout, "", bin, all...)
		if bad := firewallCmdErrors(out, err != nil); bad != "" {
			return fmt.Errorf("%s", bad)
		}
		if err != nil && strings.TrimSpace(out) == "" {
			return err
		}
	}
	return nil
}

// firewallRemove always removes the permanent copy, and removes the runtime
// copy only when firewalld is running.
func firewallRemove(ctx context.Context, bin, flag string, items []string, running bool) error {
	args := make([]string, 0, len(items))
	for _, item := range items {
		args = append(args, flag+item)
	}
	prefixes := [][]string{{"--permanent"}}
	if running {
		prefixes = append([][]string{nil}, prefixes...)
	}
	for _, prefix := range prefixes {
		all := append(append([]string{}, prefix...), args...)
		out, err := execCmd(ctx, batchTimeout, "", bin, all...)
		if bad := firewallCmdErrors(out, err != nil); bad != "" {
			return fmt.Errorf("%s", bad)
		}
		if err != nil && strings.TrimSpace(out) == "" {
			return err
		}
	}
	return nil
}

// firewallCmdErrors picks the real errors out of firewall-cmd output. With
// several items it can exit 0 even when some failed, and ALREADY_ENABLED /
// NOT_ENABLED come as warnings: the rule is already as wanted.
func firewallCmdErrors(out string, failed bool) string {
	var bad []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		lower := strings.ToLower(line)
		expected := strings.Contains(lower, "already_enabled") || strings.Contains(lower, "not_enabled")
		switch {
		case line == "", line == "success", expected:
		case strings.HasPrefix(line, "Error:"), strings.HasPrefix(line, "Warning:"), failed:
			bad = append(bad, line)
		}
	}
	return strings.Join(bad, "; ")
}

func syncUFW(ctx context.Context, prev, want []string) ([]string, error) {
	bin := look("ufw")
	if bin == "" {
		return prev, fmt.Errorf("没有找到 ufw")
	}
	applied := prev
	for _, rule := range minus(prev, want) {
		args := append([]string{"delete", "allow"}, strings.Fields(rule)...)
		if err := run(ctx, bin, args...); err != nil && !missingRule(err) {
			return applied, fmt.Errorf("ufw：%w", err)
		}
		applied = minus(applied, []string{rule})
	}
	for _, rule := range minus(want, prev) {
		args := append([]string{"allow"}, strings.Fields(rule)...)
		if err := run(ctx, bin, args...); err != nil && !already(err) {
			// With IPv6 off, ufw does not filter IPv6 at all. Do not record the
			// skipped rule, so a later sync retries it if IPv6 is enabled.
			if strings.Contains(strings.ToLower(err.Error()), "ipv6") {
				continue
			}
			return applied, fmt.Errorf("ufw：%w", err)
		}
		applied = union(applied, []string{rule})
	}
	return applied, nil
}

// dropLegacy takes back the broad port openings older versions made. The old
// file did not say which host firewall was active, so each backend is retained
// as pending until it is available and has been cleaned once.
func dropLegacy(ctx context.Context, dataDir string, fw, uw, release bool) error {
	path := filepath.Join(dataDir, legacyFile)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取旧版主机防火墙状态：%w", err)
	}

	var state legacyState
	var items []legacyPort
	if err := json.Unmarshal(raw, &items); err == nil && items != nil {
		var specs []string
		for _, item := range items {
			if item.TCP {
				specs = append(specs, strconv.Itoa(item.Port)+"/tcp")
			}
			if item.UDP {
				specs = append(specs, strconv.Itoa(item.Port)+"/udp")
			}
		}
		state.Firewalld = sortedUnique(specs)
		state.UFW = sortedUnique(specs)
	} else if err := json.Unmarshal(raw, &state); err != nil {
		return fmt.Errorf("读取旧版主机防火墙状态：%w", err)
	}

	if (fw || release) && len(state.Firewalld) > 0 {
		bin := look("firewall-cmd")
		if bin == "" {
			return fmt.Errorf("撤掉旧版 firewalld 端口：没有找到 firewall-cmd")
		}
		if err := firewallRemove(ctx, bin, "--remove-port=", state.Firewalld, fw); err != nil {
			return fmt.Errorf("撤掉旧版 firewalld 端口：%w", err)
		}
		state.Firewalld = nil
	}
	if (uw || release) && len(state.UFW) > 0 {
		bin := look("ufw")
		if bin == "" {
			return fmt.Errorf("撤掉旧版 UFW 端口：没有找到 ufw")
		}
		for len(state.UFW) > 0 {
			spec := state.UFW[0]
			if err := run(ctx, bin, "delete", "allow", spec); err != nil && !missingRule(err) {
				if saveErr := saveLegacy(path, state); saveErr != nil {
					return fmt.Errorf("撤掉旧版 UFW 端口：%v；保存迁移状态：%w", err, saveErr)
				}
				return fmt.Errorf("撤掉旧版 UFW 端口：%w", err)
			}
			state.UFW = state.UFW[1:]
		}
	}
	return saveLegacy(path, state)
}

func saveLegacy(path string, state legacyState) error {
	if len(state.Firewalld) == 0 && len(state.UFW) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	_, err = writeIfChanged(path, append(raw, '\n'), 0o600)
	return err
}

func firewalldRunning(ctx context.Context) bool {
	bin := look("firewall-cmd")
	if bin == "" {
		return false
	}
	out, err := output(ctx, bin, "--state")
	return err == nil && strings.EqualFold(strings.TrimSpace(out), "running")
}

func ufwActive(ctx context.Context) bool {
	bin := look("ufw")
	if bin == "" {
		return false
	}
	out, _ := output(ctx, bin, "status")
	for _, line := range strings.Split(out, "\n") {
		if strings.EqualFold(strings.TrimSpace(line), "Status: active") {
			return true
		}
	}
	return false
}

func loadHost(dir string) (hostState, error) {
	var st hostState
	path := filepath.Join(dir, hostFile)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return st, nil
	}
	if err != nil {
		return st, fmt.Errorf("读取主机防火墙状态：%w", err)
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, fmt.Errorf("读取主机防火墙状态：%w", err)
	}
	return st, nil
}

func saveHost(dir string, st hostState) error {
	path := filepath.Join(dir, hostFile)
	if len(st.Firewalld) == 0 && len(st.UFW) == 0 {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	_, err = writeIfChanged(path, append(raw, '\n'), 0o600)
	return err
}

func already(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already") || strings.Contains(msg, "exists") || strings.Contains(msg, "skipping")
}

func missingRule(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not_enabled") || strings.Contains(msg, "not enabled") ||
		strings.Contains(msg, "could not find") || strings.Contains(msg, "non-existent") ||
		strings.Contains(msg, "rule not found") || strings.Contains(msg, "no such")
}

func sortedUnique(in []string) []string {
	out := uniqueSorted(in)
	if out == nil {
		return []string{}
	}
	sort.Strings(out)
	return out
}

// minus returns the items of a that are not in b, keeping a's order.
func minus(a, b []string) []string {
	drop := map[string]struct{}{}
	for _, item := range b {
		drop[item] = struct{}{}
	}
	var out []string
	for _, item := range a {
		if _, ok := drop[item]; !ok {
			out = append(out, item)
		}
	}
	return out
}

func union(a, b []string) []string {
	return append(append([]string(nil), a...), minus(b, a)...)
}
