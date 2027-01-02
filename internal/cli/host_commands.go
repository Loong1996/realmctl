package cli

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/updatecenter"
	"github.com/Loong1996/HopAxis/v2/scripts"
)

const hostPath = "/usr/sbin:/usr/bin:/sbin:/bin:/usr/local/bin"

type hostCommand struct {
	role, dir                  string
	check, yes, native, docker bool
}

func (h *hostCommand) parse(fs *flag.FlagSet, args []string, uninstall bool) error {
	if len(args) != 0 && !strings.HasPrefix(args[0], "-") {
		h.role, args = args[0], args[1:]
	}
	seenRole := h.role != ""
	for _, arg := range args {
		if strings.TrimLeft(strings.SplitN(arg, "=", 2)[0], "-") == "role" && strings.HasPrefix(arg, "-") {
			if seenRole {
				return errors.New("角色只能指定一次")
			}
			seenRole = true
		}
	}
	roles := "controller 或 node"
	if uninstall {
		roles += " 或 all"
	}
	fs.StringVar(&h.dir, "dir", "/opt/hopaxis", "Docker 面板安装目录")
	fs.BoolVar(&h.check, "check", false, "仅检查并预览，不停机或提交任务")
	cleanup := fs.Name() == "hopaxis cleanup"
	if cleanup {
		fs.BoolVar(&h.yes, "yes", false, "跳过交互确认，仅清理受管残留。无安装记录的正式版镜像须另行交互确认")
	} else {
		fs.StringVar(&h.role, "role", h.role, roles+"，单一角色可省略")
		fs.BoolVar(&h.native, "native", false, "只处理原生部署")
		fs.BoolVar(&h.docker, "docker", false, "只处理 Docker 部署")
		fs.BoolVar(&h.yes, "yes", false, "已确认当前范围和中断风险，跳过交互确认")
	}
	if err := parse(fs, args); err != nil {
		return err
	}
	if cleanup && h.role != "" {
		return errors.New("cleanup 仅支持 --check、--yes 和 --dir，清空角色数据请使用 uninstall")
	}
	if h.role == "panel" {
		h.role = "controller"
	}
	if !filepath.IsAbs(h.dir) || filepath.Clean(h.dir) != h.dir || h.dir == "/" {
		return errors.New("--dir 需要规范的绝对安装目录，不能使用根目录")
	}
	if h.native && h.docker || h.role != "" && h.role != "controller" && h.role != "node" && !(uninstall && h.role == "all") {
		return errors.New("请指定 " + roles + "，仅选择一种部署方式")
	}
	return nil
}

func pythonForLifecycle() (string, error) {
	for _, path := range []string{"/usr/bin/python3", "/bin/python3", "/usr/local/bin/python3"} {
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0111 != 0 {
			return path, nil
		}
	}
	for _, item := range []struct{ name, cmd string }{
		{"apt-get", "apt-get update && apt-get install -y python3"},
		{"dnf", "dnf install -y python3"}, {"yum", "yum install -y python3"},
		{"apk", "apk add python3"}, {"pacman", "pacman -S --needed python"},
		{"zypper", "zypper --non-interactive install python3"},
	} {
		if _, err := exec.LookPath(item.name); err == nil {
			return "", fmt.Errorf("缺少 Python 3，请用 root 执行\n%s", item.cmd)
		}
	}
	return "", errors.New("请从系统软件源安装 Python 3")
}

func localUninstall(fs *flag.FlagSet, args []string) error {
	var h hostCommand
	var purge bool
	cleanup := fs.Name() == "hopaxis cleanup"
	if !cleanup {
		fs.BoolVar(&purge, "purge", false, "永久删除所选角色的受管数据、凭据和安装文件，清理闲置的受管镜像，最后一个角色还会尝试清理共享程序")
	}
	if err := h.parse(fs, args, true); err != nil {
		return err
	}
	if purge && h.yes && h.role == "" {
		return errors.New("非交互清空必须指定角色，例如 hopaxis uninstall node --purge --yes")
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return errors.New("请在 Linux 宿主机用 root 执行")
	}
	python, err := pythonForLifecycle()
	if err != nil {
		return err
	}
	opts := []string{"-I", "-B", "-c", scripts.LinuxManager}
	if cleanup {
		opts = append(opts, "cleanup", h.dir)
	} else {
		opts = append(opts, "lifecycle", h.role, h.dir)
	}
	for key, on := range map[string]bool{"purge": purge, "yes": h.yes, "check": h.check, "native": h.native, "docker": h.docker} {
		if on {
			opts = append(opts, key)
		}
	}
	// Once confirmed finish the operation even if the initiating context
	// expires. The helper revalidates each binding before making changes.
	cmd := exec.Command(python, opts...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = []string{"PATH=" + hostPath, "LC_ALL=C.UTF-8"}
	return cmd.Run()
}

type hostUpgrade struct {
	hostCommand
	address, pin, ca, id, version, password, otp, approval, bridge string
	accelerate, systemCA, syncHost                                 bool
	timeout                                                        time.Duration
}

func localUpdate(ctx context.Context, fs *flag.FlagSet, args []string) error {
	var h hostUpgrade
	fs.BoolVar(&h.syncHost, "sync-host", false, "同时升级标准 Docker 面板的宿主机命令和监管服务")
	supervisor := fs.Bool("supervisor", false, "单独升级标准 Compose 部署的本机更新服务，须指定 node 或 controller")
	fs.StringVar(&h.address, "controller", "", "面板管理通信的 HTTPS 根地址（不带 /admin）")
	fs.StringVar(&h.pin, "fingerprint", "", "管理员核实的管理通信公钥指纹 SHA-256")
	fs.StringVar(&h.ca, "ca", "", "面板的受信 CA 文件")
	fs.BoolVar(&h.systemCA, "system-ca", false, "显式指定 --controller 的公开 HTTPS 站点由系统 CA 核验，适用于 Caddy 反代")
	fs.StringVar(&h.id, "id", "", "节点编号，默认读取本机接入记录")
	fs.StringVar(&h.version, "version", "", "v2.x.y，面板默认最新版，节点默认跟随面板")
	fs.StringVar(&h.password, "password-file", "", "主管理员密码文件，省略时从终端隐藏读取")
	fs.StringVar(&h.otp, "otp-file", "", "登录动态码或恢复码文件")
	fs.StringVar(&h.approval, "approval-otp-file", "", "面板升级复核所需的另一个动态码或恢复码文件")
	fs.BoolVar(&h.accelerate, "accelerate", false, "节点升级优先使用面板补包")
	fs.DurationVar(&h.timeout, "timeout", 16*time.Minute, "等待回执时限，超时不撤回已发布的任务")
	if err := h.parse(fs, args, false); err != nil {
		return err
	}
	if *supervisor {
		if h.syncHost {
			return errors.New("请单独使用 --supervisor 或 --sync-host")
		}
		if h.address != "" || h.pin != "" || h.ca != "" || h.systemCA || h.id != "" || h.accelerate || h.password != "" || h.otp != "" || h.approval != "" {
			return errors.New("--supervisor 仅操作本机，不能同时提供面板地址、节点编号、加速或认证参数")
		}
		if h.version != "" && !updatecenter.ValidVersion(h.version) {
			return errors.New("请指定有效的正式版本号")
		}
		return h.refreshSupervisor(ctx)
	}
	if h.systemCA && (h.address == "" || h.pin != "" || h.ca != "") {
		return errors.New("--system-ca 需明确指定已核对的 --controller HTTPS 地址，不能和 --ca、--fingerprint 同用")
	}
	if h.pin != "" && h.ca != "" || h.version != "" && !updatecenter.ValidVersion(h.version) || h.timeout <= 0 {
		return errors.New("请核对指纹或 CA、正式版本号和等待时限")
	}
	if err := h.resolve("/etc/hopaxis", "/var/lib/hopaxis/controller"); err != nil {
		return err
	}
	if h.syncHost && h.role != "controller" {
		return errors.New("仅 Docker 面板支持 --sync-host")
	}
	client, err := h.client()
	if err != nil {
		return err
	}
	defer client.CloseIdleConnections()
	return h.update(ctx, client)
}

// An installer-selected origin and its trust anchor must both come from
// a local, non-writable-by-others record. Do not follow a replaced symlink.
func installationFile(path string) ([]byte, error) {
	for _, part := range []string{filepath.Dir(path), path} {
		st, err := os.Lstat(part)
		if err != nil {
			return nil, err
		}
		owner, ok := st.Sys().(*syscall.Stat_t)
		if !ok || owner.Uid != uint32(os.Geteuid()) || st.Mode().Perm()&0022 != 0 ||
			(part != path && !st.IsDir()) || (part == path && (!st.Mode().IsRegular() || st.Size() > 1<<20)) {
			return nil, errors.New("安装记录或目录权限不符，请以安装用户核对")
		}
	}
	return os.ReadFile(path)
}

// Only read individual fields. Never evaluate a shell script, import proxy
// variables, or substitute explicit connection details from the environment.
func hostValues(path string) map[string]string {
	out := map[string]string{}
	if p, err := installationFile(path); err == nil {
		for _, line := range strings.Split(string(p), "\n") {
			k, v, ok := strings.Cut(line, "=")
			if ok {
				out[k] = strings.Trim(v, "\"' \r")
			}
		}
	}
	return out
}

func (h *hostUpgrade) resolve(base, data string) error {
	request := filepath.Join(base, ".node-install", "request")
	raw, _ := installationFile(request)
	fields := strings.Split(string(raw), "\n")
	nodeDocker := len(fields) >= 11 && fields[0] == "docker"
	panel := filepath.Join(h.dir, ".install")
	service := func(role string) bool {
		for _, name := range []string{role + ".env", ".installed-hopaxis-" + role + ".service", ".installed-hopaxis-" + role} {
			if _, err := os.Stat(filepath.Join(base, name)); err == nil {
				return true
			}
		}
		return false
	}
	_, panelErr := os.Stat(panel)
	if h.role == "" {
		node := h.id != "" || !h.native && nodeDocker || !h.docker && service("node")
		controller := !h.native && panelErr == nil || !h.docker && service("controller")
		if controller == node {
			return errors.New("无法唯一识别安装角色，请指定 hopaxis update controller 或 hopaxis update node，必要时加 --dir")
		}
		if controller {
			h.role = "controller"
		} else {
			h.role = "node"
		}
	}
	if h.role == "node" {
		env := hostValues(filepath.Join(base, "node.env"))
		addr, id, fp := env["HOPAXIS_CONTROLLER"], env["HOPAXIS_NODE_ID"], env["HOPAXIS_FINGERPRINT"]
		if nodeDocker && !h.native {
			if service("node") && !h.docker {
				return errors.New("请明确选择 --native 或 --docker")
			}
			id, addr, fp = fields[4], fields[5], fields[6]
		} else if h.docker || id == "" && fields[0] == "native" && len(fields) >= 11 {
			if h.docker {
				return errors.New("缺少 Docker 节点接入记录")
			}
			id, addr, fp = fields[4], fields[5], fields[6]
		}
		if h.id != "" && id != "" && h.id != id {
			return errors.New("节点编号与本机安装记录不符")
		}
		if h.id == "" {
			h.id = id
		}
		if h.address == "" {
			h.address = addr
		}
		if h.pin == "" && h.ca == "" && !h.systemCA {
			h.pin = fp
		}
		if h.id == "" || h.pin == "" && h.ca == "" && !h.systemCA {
			return errors.New("请核对本机节点安装记录或指定 --id、--controller 和 --fingerprint")
		}
		return nil
	}
	if h.id != "" || h.accelerate {
		return errors.New("--id 和 --accelerate 仅适用于更新节点")
	}
	if !h.native && (panelErr == nil || h.docker) {
		if service("controller") && !h.docker {
			return errors.New("请明确选择 --native 或 --docker")
		}
		row, err := installationFile(panel)
		p := strings.Fields(string(row))
		if err != nil || len(p) != 10 {
			return errors.New("请用 --dir 指定面板安装目录")
		}
		h.docker = true
		if h.address == "" {
			addr := p[3]
			if addr == "0.0.0.0" {
				addr = "127.0.0.1"
			}
			h.address = "https://" + net.JoinHostPort(strings.Trim(addr, "[]"), p[4])
		}
		if h.ca == "" && h.pin == "" && !h.systemCA {
			h.ca = filepath.Join(h.dir, "controller-ca.pem")
			if _, err := installationFile(h.ca); err != nil {
				return errors.New("请核对本机 Docker 面板 CA 文件或指定 --fingerprint")
			}
		}
		h.bridge = "/var/lib/hopaxis-updates/hopaxis-panel/controller/mailbox"
	} else {
		if h.address == "" {
			addr := hostValues(filepath.Join(base, "controller.env"))["HOPAXIS_LISTEN"]
			if addr == "" {
				addr = "127.0.0.1:9800"
			}
			if host, port, err := net.SplitHostPort(addr); err == nil && (host == "" || host == "0.0.0.0" || host == "::") {
				addr = net.JoinHostPort("127.0.0.1", port)
			}
			h.address = "https://" + addr
		}
		if h.ca == "" && h.pin == "" && !h.systemCA {
			h.ca = filepath.Join(data, "controller-ca.pem")
		}
		h.bridge = updatecenter.NativeBridge(data)
	}
	return nil
}

func (h *hostUpgrade) client() (*http.Client, error) {
	u, err := url.Parse(h.address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.TrimSuffix(u.Path, "/") != "" {
		return nil, errors.New("请核对管理通信地址 --controller https://面板域名:端口，不带 /admin")
	}
	h.address = strings.TrimSuffix(h.address, "/")
	cfg := &tls.Config{MinVersion: tls.VersionTLS13}
	if h.pin != "" {
		cfg, err = identity.Pin(h.pin)
		if err != nil {
			return nil, err
		}
	} else if !h.systemCA {
		pem, e := os.ReadFile(h.ca)
		pool := x509.NewCertPool()
		if e != nil || !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("请用 root 核对本机面板 CA 文件，或指定 --controller 和 --fingerprint")
		}
		cfg.RootCAs = pool
	}
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 2 * time.Minute, Transport: &http.Transport{TLSClientConfig: cfg}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}
