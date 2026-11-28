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
		Clear(ctx)
		_ = os.Remove(filepath.Join(dataDir, "opened-ports.json"))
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
	detail := openHostFirewall(ctx, dataDir, portsOf(plan))
	return Status{Applied: true, Backend: backend, Detail: detail}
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
	if err := os.WriteFile(path, []byte(plan.NFT()), 0o644); err != nil {
		return err
	}
	runQuiet(ctx, nft, "delete", "table", "inet", "realmctl")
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
	if err := applyFamily(ctx, "iptables", plan, useSet, plan.V4); err != nil {
		return err
	}
	if look("ip6tables") != "" {
		if err := applyFamily(ctx, "ip6tables", plan, useSet, plan.V6); err != nil {
			return err
		}
	}
	return nil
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
	clearFamily(ctx, bin)
	if err := run(ctx, tool, "-N", "REALMCTL"); err != nil {
		return err
	}
	if err := run(ctx, tool, "-I", "INPUT", "1", "-j", "REALMCTL"); err != nil {
		return err
	}
	setName := "realmctl4"
	if bin == "ip6tables" {
		setName = "realmctl6"
	}
	accept := func(proto string, port int) error {
		dport := strconv.Itoa(port)
		if useSet && len(src) > 0 {
			return run(ctx, tool, "-A", "REALMCTL", "-p", proto, "-m", "set", "--match-set", setName, "src", "--dport", dport, "-j", "ACCEPT")
		}
		for _, addr := range src {
			if err := run(ctx, tool, "-A", "REALMCTL", "-p", proto, "-s", addr, "--dport", dport, "-j", "ACCEPT"); err != nil {
				return err
			}
		}
		return nil
	}
	for _, port := range plan.TCPPorts {
		if err := accept("tcp", port); err != nil {
			return err
		}
		if err := run(ctx, tool, "-A", "REALMCTL", "-p", "tcp", "--dport", strconv.Itoa(port), "-j", "DROP"); err != nil {
			return err
		}
	}
	for _, port := range plan.UDPPorts {
		if err := accept("udp", port); err != nil {
			return err
		}
		if err := run(ctx, tool, "-A", "REALMCTL", "-p", "udp", "--dport", strconv.Itoa(port), "-j", "DROP"); err != nil {
			return err
		}
	}
	return nil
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

func openHostFirewall(ctx context.Context, dataDir string, want []OpenPort) string {
	prev := loadOpened(dataDir)
	var notes []string
	if firewalldRunning(ctx) {
		if err := syncFirewalld(ctx, prev, want); err != nil {
			notes = append(notes, "firewalld："+err.Error())
		}
	}
	if ufwActive(ctx) {
		if err := syncUFW(ctx, prev, want); err != nil {
			notes = append(notes, "ufw："+err.Error())
		}
	}
	_ = saveOpened(dataDir, want)
	return strings.Join(notes, "；")
}

func syncFirewalld(ctx context.Context, prev, want []OpenPort) error {
	bin := look("firewall-cmd")
	if bin == "" {
		return fmt.Errorf("没有找到 firewall-cmd")
	}
	for _, item := range prev {
		for _, spec := range portSpecs(item) {
			if containsPort(want, spec) {
				continue
			}
			runQuiet(ctx, bin, "--remove-port="+spec)
			runQuiet(ctx, bin, "--permanent", "--remove-port="+spec)
		}
	}
	for _, item := range want {
		for _, spec := range portSpecs(item) {
			if err := run(ctx, bin, "--add-port="+spec); err != nil && !already(err) {
				return err
			}
			if err := run(ctx, bin, "--permanent", "--add-port="+spec); err != nil && !already(err) {
				return err
			}
		}
	}
	return nil
}

func syncUFW(ctx context.Context, prev, want []OpenPort) error {
	bin := look("ufw")
	if bin == "" {
		return fmt.Errorf("没有找到 ufw")
	}
	for _, item := range prev {
		for _, spec := range portSpecs(item) {
			if containsPort(want, spec) {
				continue
			}
			runQuiet(ctx, bin, "delete", "allow", spec)
		}
	}
	for _, item := range want {
		for _, spec := range portSpecs(item) {
			if err := run(ctx, bin, "allow", spec); err != nil && !already(err) {
				return err
			}
		}
	}
	return nil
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
	return strings.Contains(msg, "already") || strings.Contains(msg, "exists") || strings.Contains(msg, "not_enabled")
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

func output(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}
