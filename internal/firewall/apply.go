package firewall

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Status struct {
	Applied bool   `json:"applied"`
	Backend string `json:"backend"`
	Error   string `json:"error"`
	Detail  string `json:"detail"`
}

var (
	detectMu sync.Mutex
	detected string
)

// Detect picks nft when the kernel accepts it, else iptables. The probe runs
// again if tools were missing, including after a dependency installation.
func Detect() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	detectMu.Lock()
	defer detectMu.Unlock()
	if detected == "" {
		detected = detect()
	}
	return detected
}

func detect() string {
	nft := look("nft")
	if nft != "" && nftUsable(nft) {
		return "nft"
	}
	if look("iptables") != "" {
		return "iptables"
	}
	if nft != "" {
		return "nft" // let Apply report why nft does not work
	}
	return ""
}

func nftUsable(nft string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := output(ctx, nft, "list", "tables")
	if err == nil {
		return true
	}
	// Not being root is not a reason to fall back; a missing nf_tables is.
	return !strings.Contains(strings.ToLower(out), "not supported")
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
		return Status{Backend: "auto", Error: "没有找到能用的 nft 或 iptables"}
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
	if err := openHostFirewall(ctx, dataDir, plan); err != nil {
		return Status{Backend: backend, Error: err.Error()}
	}
	if err := ClearExcept(ctx, backend); err != nil {
		return Status{Backend: backend, Error: err.Error()}
	}
	return Status{Applied: true, Backend: backend}
}

func Release(ctx context.Context, dataDir string) error {
	if err := releaseHostPorts(ctx, dataDir); err != nil {
		return err
	}
	return Clear(ctx)
}

// Clear removes realmctl's own rules from every backend.
func Clear(ctx context.Context) error {
	return ClearExcept(ctx, "")
}

// ClearExcept removes realmctl's rules from every backend but keep, so a
// backend switch does not leave the old filter dropping new sources.
func ClearExcept(ctx context.Context, keep string) error {
	if runtime.GOOS != "linux" {
		return nil
	}
	var errs []error
	if keep != "nft" {
		if nft := look("nft"); nft != "" {
			if err := run(ctx, nft, "delete", "table", "inet", "realmctl"); err != nil && !missingObject(err) && !nftUnsupported(err) {
				errs = append(errs, fmt.Errorf("清理 nft：%w", err))
			}
		}
	}
	if keep != "iptables" {
		for _, bin := range []string{"iptables", "ip6tables"} {
			if err := clearFamily(ctx, bin); err != nil {
				errs = append(errs, err)
			}
		}
		if ipset := look("ipset"); ipset != "" {
			for _, name := range []string{"realmctl4", "realmctl6", "realmctl4-new", "realmctl6-new"} {
				if err := run(ctx, ipset, "destroy", name); err != nil && !missingObject(err) {
					errs = append(errs, fmt.Errorf("清理 ipset %s：%w", name, err))
				}
			}
		}
	}
	return errors.Join(errs...)
}

func applyNFT(ctx context.Context, plan Plan, dataDir string) error {
	nft := look("nft")
	if nft == "" {
		return fmt.Errorf("没有找到 nft")
	}
	path := filepath.Join(dataDir, "realmctl.nft")
	if _, err := writeIfChanged(path, []byte(plan.NFTTransaction()), 0o644); err != nil {
		return err
	}
	if err := run(ctx, nft, "-f", path); err != nil {
		return fmt.Errorf("nft：%w", err)
	}
	return nil
}

func applyIPTables(ctx context.Context, plan Plan) error {
	if look("iptables") == "" {
		return fmt.Errorf("没有找到 iptables")
	}
	if look("ip6tables") == "" {
		return fmt.Errorf("没有找到 ip6tables，不能只挡 IPv4")
	}
	ipset := look("ipset")
	useSet := ipset != ""
	if useSet {
		if err := loadSet(ctx, ipset, "realmctl4", "inet", plan.V4); err != nil {
			return err
		}
		if err := loadSet(ctx, ipset, "realmctl6", "inet6", plan.V6); err != nil {
			return err
		}
	}
	if err := applyFamily(ctx, "iptables", plan, useSet, plan.V4); err != nil {
		return err
	}
	if err := applyFamily(ctx, "ip6tables", plan, useSet, plan.V6); err != nil {
		return err
	}
	if useSet {
		// An empty family is no longer referenced by the chain, so it can go now.
		emptySets := []struct {
			name  string
			empty bool
		}{{"realmctl4", len(plan.V4) == 0}, {"realmctl6", len(plan.V6) == 0}}
		for _, set := range emptySets {
			if !set.empty {
				continue
			}
			if err := run(ctx, ipset, "destroy", set.name); err != nil && !missingObject(err) {
				return fmt.Errorf("清理 ipset %s：%w", set.name, err)
			}
		}
	}
	return nil
}

// loadSet fills a scratch set in one ipset process and swaps it in. The live
// set is never empty, so allowed sources do not lose packets on every sync.
func loadSet(ctx context.Context, ipset, name, family string, elems []string) error {
	if len(elems) == 0 {
		return nil
	}
	tmp := name + "-new"
	if err := run(ctx, ipset, "create", name, "hash:net", "family", family, "-exist"); err != nil {
		return fmt.Errorf("ipset：%w", err)
	}
	runQuiet(ctx, ipset, "destroy", tmp)
	var b strings.Builder
	fmt.Fprintf(&b, "create %s hash:net family %s\n", tmp, family)
	for _, elem := range ipsetEntries(elems) {
		fmt.Fprintf(&b, "add %s %s\n", tmp, elem)
	}
	// -exist: 1.2.3.4 and 1.2.3.4/32 are the same element to ipset.
	if err := runStdin(ctx, ipset, b.String(), "restore", "-exist"); err != nil {
		runQuiet(ctx, ipset, "destroy", tmp)
		return fmt.Errorf("ipset：%w", err)
	}
	if err := run(ctx, ipset, "swap", tmp, name); err != nil {
		runQuiet(ctx, ipset, "destroy", tmp)
		return fmt.Errorf("ipset：%w", err)
	}
	runQuiet(ctx, ipset, "destroy", tmp)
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
	// Create the chain first, fill it atomically, and only then expose it from
	// INPUT. If restore fails during first install, no empty-chain fail-open jump
	// is left behind; an existing live chain remains populated until COMMIT.
	if err := run(ctx, tool, "-N", "REALMCTL"); err != nil && !existsMsg(err) {
		return err
	}
	if err := runStdin(ctx, restoreBin, chainRestore(bin, plan, useSet, src), "--noflush"); err != nil {
		return fmt.Errorf("%s：%w", bin, err)
	}
	if err := ensureJump(ctx, tool); err != nil {
		return err
	}
	return nil
}

func ensureJump(ctx context.Context, tool string) error {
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
	for _, line := range ruleLines(plan, useSet, src, setName, bin == "ip6tables") {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString("COMMIT\n")
	return b.String()
}

func existsMsg(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already") || strings.Contains(msg, "exist")
}

func clearFamily(ctx context.Context, bin string) error {
	tool := look(bin)
	if tool == "" {
		return nil
	}
	// A jump can end up listed twice; keep deleting until the check says none
	// remain. Checking first distinguishes "not present" from a real delete error.
	for i := 0; i < 64; i++ {
		if err := run(ctx, tool, "-C", "INPUT", "-j", "REALMCTL"); err != nil {
			break
		}
		if err := run(ctx, tool, "-D", "INPUT", "-j", "REALMCTL"); err != nil {
			return fmt.Errorf("清理 %s 跳转：%w", bin, err)
		}
	}
	if err := run(ctx, tool, "-F", "REALMCTL"); err != nil && !missingObject(err) {
		return fmt.Errorf("清理 %s 链：%w", bin, err)
	}
	if err := run(ctx, tool, "-X", "REALMCTL"); err != nil && !missingObject(err) {
		return fmt.Errorf("删除 %s 链：%w", bin, err)
	}
	return nil
}

func nftUnsupported(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "not supported")
}

func missingObject(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such") || strings.Contains(msg, "no chain") ||
		strings.Contains(msg, "not found") || strings.Contains(msg, "does not exist") || strings.Contains(msg, "not exist") ||
		strings.Contains(msg, "not_enabled") || strings.Contains(msg, "not enabled") ||
		strings.Contains(msg, "set with the given name does not exist")
}

// writeIfChanged writes data atomically unless the file already holds it.
func writeIfChanged(path string, data []byte, mode os.FileMode) (bool, error) {
	if prev, err := os.ReadFile(path); err == nil && bytes.Equal(prev, data) {
		return false, nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return false, err
	}
	return true, nil
}
