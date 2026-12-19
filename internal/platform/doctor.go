// Package platform inspects the current machine. Installation is a separate,
// explicit operation limited to tools used by realmctl.
package platform

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/paths"
)

type Check struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}
type Report struct {
	OS         string   `json:"os"`
	Arch       string   `json:"arch"`
	Release    string   `json:"release"`
	Kernel     string   `json:"kernel"`
	Root       bool     `json:"root"`
	Backend    string   `json:"backend"`
	Manager    string   `json:"manager"`
	Checks     []Check  `json:"checks"`
	Packages   []string `json:"packages"`
	Plan       string   `json:"plan"`
	CanInstall bool     `json:"can_install"`
}

func osName(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "PRETTY_NAME=") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "PRETTY_NAME="))
		if text, err := strconv.Unquote(value); err == nil {
			value = text
		}
		value = strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return -1
			}
			return r
		}, value)
		return strings.Trim(value, "'\"")
	}
	return ""
}
func file(name string) string { data, _ := os.ReadFile(name); return strings.TrimSpace(string(data)) }
func exists(name string) bool { _, err := os.Stat(name); return err == nil }
func executable(name string) bool {
	st, err := os.Stat(name)
	return err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0
}
func has(name string) bool { _, err := exec.LookPath(name); return err == nil }

func (r *Report) check(key, label string, ok bool, detail, onFail string) {
	if !ok {
		detail = onFail
	}
	r.Checks = append(r.Checks, Check{key, label, ok, detail})
}

type requirements struct {
	nft, ipt4, ipt6, ssh, tar, utils, certs bool
	firewall, backend                       string
}

func packages(manager string, d requirements) []string {
	needed := []string{}
	if !d.ssh {
		pkg := "openssh-client"
		if manager == "dnf" || manager == "yum" {
			pkg = "openssh-clients"
		}
		needed = append(needed, pkg)
	}
	if !d.tar {
		needed = append(needed, "tar")
	}
	if !d.utils {
		needed = append(needed, "coreutils")
	}
	if !d.certs {
		needed = append(needed, "ca-certificates")
	}
	needsIPT := d.backend == "iptables" || d.firewall == "iptables"
	needsNFT := d.backend == "nft" || d.firewall == "nft"
	if !d.nft && (needsNFT || !needsIPT && (!d.ipt4 || !d.ipt6)) {
		needed = append(needed, "nftables")
	}
	if needsIPT && (!d.ipt4 || !d.ipt6) {
		needed = append(needed, "iptables")
		if manager == "apk" && !d.ipt6 {
			needed = append(needed, "ip6tables")
		}
	}
	sort.Strings(needed)
	return needed
}

func Inspect(ctx context.Context, exeDir string, st model.State) Report {
	r := Report{OS: runtime.GOOS, Arch: runtime.GOARCH, Root: os.Geteuid() == 0, Release: runtime.GOOS, Packages: []string{}}
	linux := r.OS == "linux"
	if linux {
		if label := osName(file("/etc/os-release")); label != "" {
			r.Release = label
		}
		r.Kernel = file("/proc/sys/kernel/osrelease")
		for _, manager := range []string{"apt-get", "dnf", "yum", "apk"} {
			if _, ok := managerPath(manager); ok {
				r.Manager = manager
				break
			}
		}
	}
	r.check("platform", "系统与架构", linux && (r.Arch == "amd64" || r.Arch == "arm64" || r.Arch == "arm"), r.Release+" · "+r.Arch, "完整计量需要 Linux，预编译包支持 x86_64、ARM64 和 ARMv7")
	r.check("realm", "Realm 转发程序", executable(paths.ResolveRealm(exeDir, st.Settings.RealmBin)), "已找到可执行文件", "执行 realmctl realm install 或指定程序路径")
	r.check("devices", "网卡统计", linux && exists("/proc/net/dev"), "可读取 /proc/net/dev", "无法读取 Linux 网卡计数器")
	d := requirements{nft: has("nft"), ssh: has("ssh"), tar: has("tar"), utils: has("stat") && has("sha256sum") && has("mktemp"), backend: st.TrafficConfig().Backend, firewall: st.Settings.Firewall}
	d.certs = exists("/etc/ssl/certs/ca-certificates.crt") || exists("/etc/pki/tls/certs/ca-bundle.crt") || exists("/etc/ssl/cert.pem")
	ipt := func(bin string) bool { return has(bin) && has(bin+"-save") && has(bin+"-restore") }
	d.ipt4, d.ipt6 = ipt("iptables"), ipt("ip6tables")
	names := []string{"nft", "iptables", "ip6tables"}
	tools := []bool{d.nft, d.ipt4, d.ipt6}
	var ok [3]bool
	var wg sync.WaitGroup
	for i, name := range names {
		if !linux || !tools[i] {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok[i] = meter.Probe(ctx, name) == nil
		}()
	}
	wg.Wait()
	for i, name := range names {
		detail := "未找到完整工具"
		if tools[i] {
			detail = "检查内核、工具版本及 CAP_NET_ADMIN 权限"
			if i > 0 {
				detail += "，传统 iptables 还需 CAP_NET_RAW"
			}
		}
		r.check(name, []string{"nftables", "iptables · IPv4", "ip6tables · IPv6"}[i], ok[i], []string{"支持 JSON 与命名计数器", "计数读取和规则预检通过", "计数读取和规则预检通过"}[i], detail)
	}
	if ok[0] && d.backend != "iptables" {
		r.Backend = "nft"
	} else if ok[1] && d.backend != "nft" {
		r.Backend = "iptables"
	}
	r.check("systemd", "开机启动与 SSH 部署", linux && has("systemctl") && exists("/run/systemd/system"), "systemd 已运行", "可手动运行 serve，远程自动部署需要 systemd")
	r.check("ssh", "SSH 客户端", d.ssh, "可用", "本机发起 SSH 连接时需要")
	r.check("archive", "部署与校验工具", d.tar && d.utils, "tar、sha256sum、stat、mktemp 可用", "请检查 tar 和 coreutils")
	r.check("certs", "系统 CA 证书", d.certs, "已找到证书库", "下载、更新和 HTTPS 回调需要可信 CA")
	if linux {
		r.Packages = packages(r.Manager, d)
		if len(r.Packages) > 0 && r.Manager != "" {
			r.Plan = fmt.Sprintf("%x", sha256.Sum256([]byte(r.Manager+"\n"+strings.Join(r.Packages, "\n"))))
			r.CanInstall = r.Root
		}
	}
	return r
}

func managerPath(manager string) (string, bool) {
	switch manager {
	case "apt-get", "dnf", "yum", "apk":
		for _, dir := range []string{"/usr/bin", "/usr/sbin", "/sbin", "/bin"} {
			path := filepath.Join(dir, manager)
			if executable(path) {
				return path, true
			}
		}
	}
	return "", false
}
