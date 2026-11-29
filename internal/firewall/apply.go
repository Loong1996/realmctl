package firewall

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Status struct {
	Applied bool   `json:"applied"`
	Backend string `json:"backend"`
	Error   string `json:"error"`
	Detail  string `json:"detail"`
}

type OpenPort struct {
	Port int  `json:"port"`
	TCP  bool `json:"tcp"`
	UDP  bool `json:"udp"`
}

func Detect() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	if look("nft") != "" {
		return "nft"
	}
	if look("iptables") != "" {
		return "iptables"
	}
	return ""
}

func NormalizeBackend(mode string) string {
	switch mode {
	case "nft", "iptables", "off":
		return mode
	default:
		if d := Detect(); d != "" {
			return d
		}
		if runtime.GOOS != "linux" {
			return "nft"
		}
		return ""
	}
}

func Apply(ctx context.Context, plan Plan, backend, dataDir string) Status {
	backend = NormalizeBackend(backend)
	if backend == "" {
		return Status{Backend: "auto", Error: "没有找到 nft 或 iptables"}
	}
	if runtime.GOOS != "linux" {
		if backend == "off" {
			return Status{Applied: true, Backend: "off", Detail: "防火墙管理已关闭"}
		}
		return Status{Backend: backend, Error: "当前系统不能改防火墙，规则已保存，到 Linux 上同步后才会生效"}
	}
	if backend == "off" || plan.Idle {
		if err := Release(ctx, dataDir); err != nil {
			return Status{Backend: backend, Error: err.Error()}
		}
		if backend == "off" {
			return Status{Applied: true, Backend: "off", Detail: "已撤掉 realmctl 自己的防火墙规则"}
		}
		return Status{Applied: true, Backend: backend, Detail: "没有启用的转发，已撤掉 realmctl 的防火墙规则"}
	}
	var err error
	switch backend {
	case "nft":
		err = applyNFT(ctx, plan, dataDir)
	case "iptables":
		err = applyIPTables(ctx, plan)
	default:
		err = fmt.Errorf("不认识的防火墙 %s", backend)
	}
	if err != nil {
		return Status{Backend: backend, Error: err.Error()}
	}
	if err := openHostFirewall(ctx, dataDir, portsOf(plan)); err != nil {
		return Status{Backend: backend, Error: err.Error()}
	}
	return Status{Applied: true, Backend: backend}
}

func Release(ctx context.Context, dataDir string) error {
	if err := releaseHostPorts(ctx, dataDir); err != nil {
		return err
	}
	Clear(ctx)
	return nil
}

func Clear(ctx context.Context) {
	if runtime.GOOS != "linux" {
		return
	}
	if nft := look("nft"); nft != "" {
		runQuiet(ctx, nft, "delete", "table", "inet", "realmctl")
	}
	clearFamily(ctx, "iptables")
	clearFamily(ctx, "ip6tables")
	if ipset := look("ipset"); ipset != "" {
		runQuiet(ctx, ipset, "destroy", "realmctl4")
		runQuiet(ctx, ipset, "destroy", "realmctl6")
	}
}

func applyNFT(ctx context.Context, plan Plan, dataDir string) error {
	nft := look("nft")
	if nft == "" {
		return fmt.Errorf("没有找到 nft")
	}
	path := filepath.Join(dataDir, "realmctl.nft")
	if err := os.WriteFile(path, []byte(plan.NFTTransaction()), 0o644); err != nil {
		return err
	}
	if err := run(ctx, nft, "-f", path); err != nil {
		return fmt.Errorf("nft：%w", err)
	}
	return nil
}

func applyIPTables(ctx context.Context, plan Plan) error {
	ipt := look("iptables")
	if ipt == "" {
		return fmt.Errorf("没有找到 iptables")
	}
	useSet := look("ipset") != ""
	if useSet {
		if err := syncSet(ctx, "realmctl4", "inet", plan.V4); err != nil {
			return err
		}
		if err := syncSet(ctx, "realmctl6", "inet6", plan.V6); err != nil {
			return err
		}
	}
	if look("ip6tables") == "" {
		return fmt.Errorf("没有找到 ip6tables，不能只挡 IPv4")
	}
	if err := applyFamily(ctx, "iptables", plan, useSet, plan.V4); err != nil {
		return err
	}
	return applyFamily(ctx, "ip6tables", plan, useSet, plan.V6)
}

func syncSet(ctx context.Context, name, family string, elems []string) error {
	ipset := look("ipset")
	if len(elems) == 0 {
		runQuiet(ctx, ipset, "destroy", name)
		return nil
	}
	if err := run(ctx, ipset, "create", name, "hash:net", "family", family, "-exist"); err != nil {
		return fmt.Errorf("ipset：%w", err)
	}
	if err := run(ctx, ipset, "flush", name); err != nil {
		return fmt.Errorf("ipset：%w", err)
	}
	for _, elem := range elems {
		if err := run(ctx, ipset, "add", name, elem); err != nil {
			return fmt.Errorf("ipset 加入 %s：%w", elem, err)
		}
	}
	return nil
}

func applyFamily(ctx context.Context, bin string, plan Plan, useSet bool, src []string) error {
	tool := look(bin)
	if tool == "" {
		return fmt.Errorf("没有找到 %s", bin)
	}
	restoreBin := look(bin + "-restore")
	if restoreBin == "" {
		return fmt.Errorf("没有找到 %s-restore", bin)
	}
	if err := ensureJump(ctx, tool); err != nil {
		return err
	}
	if err := runStdin(ctx, restoreBin, chainRestore(bin, plan, useSet, src), "--noflush"); err != nil {
		return fmt.Errorf("%s：%w", bin, err)
	}
	return nil
}

func ensureJump(ctx context.Context, tool string) error {
	if err := run(ctx, tool, "-N", "REALMCTL"); err != nil && !existsMsg(err) {
		return err
	}
	if err := run(ctx, tool, "-C", "INPUT", "-j", "REALMCTL"); err != nil {
		if err := run(ctx, tool, "-I", "INPUT", "1", "-j", "REALMCTL"); err != nil {
			return err
		}
	}
	return nil
}

func chainRestore(bin string, plan Plan, useSet bool, src []string) string {
	setName := "realmctl4"
	if bin == "ip6tables" {
		setName = "realmctl6"
	}
	var b strings.Builder
	b.WriteString("*filter\n-F REALMCTL\n")
	for _, line := range ruleLines(plan, useSet, src, setName) {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString("COMMIT\n")
	return b.String()
}

func ruleLines(plan Plan, useSet bool, src []string, setName string) []string {
	lines := []string{"-A REALMCTL -i lo -j ACCEPT"}
	addAccept := func(proto string, port int) {
		if useSet && len(src) > 0 {
			lines = append(lines, fmt.Sprintf("-A REALMCTL -p %s -m set --match-set %s src --dport %d -j ACCEPT", proto, setName, port))
			return
		}
		for _, addr := range src {
			lines = append(lines, fmt.Sprintf("-A REALMCTL -p %s -s %s --dport %d -j ACCEPT", proto, addr, port))
		}
	}
	for _, port := range plan.TCPPorts {
		addAccept("tcp", port)
		lines = append(lines, fmt.Sprintf("-A REALMCTL -p tcp --dport %d -j DROP", port))
	}
	for _, port := range plan.UDPPorts {
		addAccept("udp", port)
		lines = append(lines, fmt.Sprintf("-A REALMCTL -p udp --dport %d -j DROP", port))
	}
	return lines
}

func existsMsg(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already") || strings.Contains(msg, "exist")
}

func clearFamily(ctx context.Context, bin string) {
	tool := look(bin)
	if tool == "" {
		return
	}
	runQuiet(ctx, tool, "-D", "INPUT", "-j", "REALMCTL")
	runQuiet(ctx, tool, "-F", "REALMCTL")
	runQuiet(ctx, tool, "-X", "REALMCTL")
}

func portsOf(plan Plan) []OpenPort {
	set := map[int]*OpenPort{}
	for _, port := range plan.TCPPorts {
		item := set[port]
		if item == nil {
			item = &OpenPort{Port: port}
			set[port] = item
		}
		item.TCP = true
	}
	for _, port := range plan.UDPPorts {
		item := set[port]
		if item == nil {
			item = &OpenPort{Port: port}
			set[port] = item
		}
		item.UDP = true
	}
	var out []OpenPort
	for _, port := range append(append([]int{}, plan.TCPPorts...), plan.UDPPorts...) {
		if item, ok := set[port]; ok {
			out = append(out, *item)
			delete(set, port)
		}
	}
	return out
}

func openHostFirewall(ctx context.Context, dataDir string, want []OpenPort) error {
	prev := loadOpened(dataDir)
	fw := firewalldRunning(ctx)
	uw := ufwActive(ctx)
	if !fw && !uw {
		return nil
	}
	applied, err := syncHost(ctx, prev, want, fw, uw)
	if saveErr := saveOpened(dataDir, applied); saveErr != nil && err == nil {
		err = saveErr
	}
	return err
}

func releaseHostPorts(ctx context.Context, dataDir string) error {
	prev := loadOpened(dataDir)
	path := filepath.Join(dataDir, "opened-ports.json")
	if len(prev) == 0 {
		_ = os.Remove(path)
		return nil
	}
	fw := firewalldRunning(ctx)
	uw := ufwActive(ctx)
	if !fw && !uw {
		return nil
	}
	applied, err := syncHost(ctx, prev, nil, fw, uw)
	if err != nil {
		_ = saveOpened(dataDir, applied)
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func syncHost(ctx context.Context, prev, want []OpenPort, fw, uw bool) ([]OpenPort, error) {
	applied := clonePorts(prev)
	var err error
	if fw {
		applied, err = syncFirewalld(ctx, applied, want)
		if err != nil {
			return applied, err
		}
	}
	if uw {
		applied, err = syncUFW(ctx, applied, want)
	}
	return applied, err
}

func syncFirewalld(ctx context.Context, prev, want []OpenPort) ([]OpenPort, error) {
	bin := look("firewall-cmd")
	if bin == "" {
		return prev, fmt.Errorf("没有找到 firewall-cmd")
	}
	return syncSpecs(prev, want, func(spec string, add bool) error {
		if add {
			if err := run(ctx, bin, "--add-port="+spec); err != nil && !already(err) {
				return err
			}
			if err := run(ctx, bin, "--permanent", "--add-port="+spec); err != nil && !already(err) {
				return err
			}
			return nil
		}
		if err := run(ctx, bin, "--remove-port="+spec); err != nil && !missingRule(err) {
			return err
		}
		if err := run(ctx, bin, "--permanent", "--remove-port="+spec); err != nil && !missingRule(err) {
			return err
		}
		return nil
	})
}

func syncUFW(ctx context.Context, prev, want []OpenPort) ([]OpenPort, error) {
	bin := look("ufw")
	if bin == "" {
		return prev, fmt.Errorf("没有找到 ufw")
	}
	return syncSpecs(prev, want, func(spec string, add bool) error {
		if add {
			if err := run(ctx, bin, "allow", spec); err != nil && !already(err) {
				return err
			}
			return nil
		}
		if err := run(ctx, bin, "delete", "allow", spec); err != nil && !missingRule(err) {
			return err
		}
		return nil
	})
}

func syncSpecs(prev, want []OpenPort, op func(spec string, add bool) error) ([]OpenPort, error) {
	applied := clonePorts(prev)
	var failed error
	for _, spec := range specsOf(prev) {
		if containsPort(want, spec) {
			continue
		}
		if err := op(spec, false); err != nil {
			failed = err
			continue
		}
		applied = dropSpec(applied, spec)
	}
	for _, spec := range specsOf(want) {
		if err := op(spec, true); err != nil {
			failed = err
			continue
		}
		applied = addSpec(applied, spec)
	}
	return applied, failed
}

func portSpecs(item OpenPort) []string {
	var out []string
	if item.TCP {
		out = append(out, strconv.Itoa(item.Port)+"/tcp")
	}
	if item.UDP {
		out = append(out, strconv.Itoa(item.Port)+"/udp")
	}
	return out
}

func containsPort(items []OpenPort, spec string) bool {
	for _, item := range items {
		for _, got := range portSpecs(item) {
			if got == spec {
				return true
			}
		}
	}
	return false
}

func firewalldRunning(ctx context.Context) bool {
	bin := look("firewall-cmd")
	if bin == "" {
		return false
	}
	out, err := output(ctx, bin, "--state")
	return err == nil && strings.Contains(out, "running")
}

func ufwActive(ctx context.Context) bool {
	bin := look("ufw")
	if bin == "" {
		return false
	}
	out, _ := output(ctx, bin, "status")
	return strings.Contains(out, "Status: active")
}

func loadOpened(dir string) []OpenPort {
	raw, err := os.ReadFile(filepath.Join(dir, "opened-ports.json"))
	if err != nil {
		return nil
	}
	var items []OpenPort
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	return items
}

func saveOpened(dir string, items []OpenPort) error {
	if items == nil {
		items = []OpenPort{}
	}
	raw, err := json.MarshalIndent(items, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "opened-ports.json"), append(raw, '\n'), 0o600)
}

func already(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already") || strings.Contains(msg, "exists")
}

func missingRule(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not_enabled") || strings.Contains(msg, "not enabled") ||
		strings.Contains(msg, "could not find") || strings.Contains(msg, "non-existent") ||
		strings.Contains(msg, "rule not found") || strings.Contains(msg, "no such")
}

func clonePorts(items []OpenPort) []OpenPort {
	if len(items) == 0 {
		return nil
	}
	return append([]OpenPort(nil), items...)
}

func specsOf(items []OpenPort) []string {
	var out []string
	for _, item := range items {
		out = append(out, portSpecs(item)...)
	}
	return out
}

func dropSpec(items []OpenPort, spec string) []OpenPort {
	port, tcp, udp, ok := parseSpec(spec)
	if !ok {
		return items
	}
	var out []OpenPort
	for _, item := range items {
		if item.Port != port {
			out = append(out, item)
			continue
		}
		if tcp {
			item.TCP = false
		}
		if udp {
			item.UDP = false
		}
		if item.TCP || item.UDP {
			out = append(out, item)
		}
	}
	return out
}

func addSpec(items []OpenPort, spec string) []OpenPort {
	port, tcp, udp, ok := parseSpec(spec)
	if !ok {
		return items
	}
	for i := range items {
		if items[i].Port != port {
			continue
		}
		items[i].TCP = items[i].TCP || tcp
		items[i].UDP = items[i].UDP || udp
		return items
	}
	return append(items, OpenPort{Port: port, TCP: tcp, UDP: udp})
}

func parseSpec(spec string) (port int, tcp, udp, ok bool) {
	parts := strings.Split(spec, "/")
	if len(parts) != 2 {
		return 0, false, false, false
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, false, false, false
	}
	switch parts[1] {
	case "tcp":
		return n, true, false, true
	case "udp":
		return n, false, true, true
	default:
		return 0, false, false, false
	}
}

func look(name string) string {
	for _, dir := range []string{"/usr/sbin", "/sbin", "/usr/bin", "/bin"} {
		path := filepath.Join(dir, name)
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			return path
		}
	}
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	return ""
}

func run(ctx context.Context, name string, args ...string) error {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func runQuiet(ctx context.Context, name string, args ...string) {
	_ = run(ctx, name, args...)
}

func runStdin(ctx context.Context, name, script string, args ...string) error {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
