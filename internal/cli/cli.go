package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"realmctl/internal/daemon"
	"realmctl/internal/install"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/panel"
	"realmctl/internal/paths"
	"realmctl/internal/peers"
	"realmctl/internal/store"
	"realmctl/internal/upgrade"
	"realmctl/internal/version"
)

func Run(args []string) int {
	if len(args) > 0 && args[0] == "managed-session" {
		if len(args) != 2 {
			return 2
		}
		if err := peers.RunSession(args[1]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	dataFlag, jsonOut, rest := extractGlobal(args)
	if len(rest) == 0 {
		fmt.Fprint(os.Stderr, usageText())
		return 2
	}
	if len(rest) == 1 && isVersionArg(rest[0]) {
		fmt.Println(version.Current())
		return 0
	}
	dataDir, err := paths.ResolveDataDir(dataFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	a := &app{dataDir: dataDir, json: jsonOut}
	if err := a.run(rest); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

type app struct {
	dataDir string
	json    bool
}

func (a *app) run(args []string) error {
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Fprint(os.Stdout, usageText())
		return nil
	case "version", "--version", "-v":
		if len(args) != 1 {
			return fmt.Errorf("用法：realmctl version")
		}
		fmt.Println(version.Current())
		return nil
	case "managed-invite":
		if len(args) != 2 {
			return errors.New("内部配对参数无效")
		}
		return adoptedInvite(args[1])
	case "managed-inspect":
		if len(args) != 2 || args[1] != "review" && args[1] != "rollback" {
			return errors.New("内部检查参数无效")
		}
		return printJSON(upgrade.InspectService(args[1] == "rollback"))
	case "managed-activate":
		if len(args) == 2 && args[1] == "--check" {
			fmt.Println(upgrade.WorkerProtocol)
			return nil
		}
		if len(args) != 1 {
			return errors.New("内部升级操作不接受参数")
		}
		return upgrade.RunWorker()
	case "serve":
		return a.serve(args[1:])
	case "panel":
		return a.panel(args[1:])
	case "api":
		return a.publicAPI(args[1:])
	case "status":
		return a.status()
	case "reload":
		return a.reload(args[1:])
	case "mfa":
		return a.mfa(args[1:])
	case "app":
		return a.apps(args[1:])
	case "peer":
		return a.peer(args[1:])
	case "ssh":
		return a.ssh(args[1:])
	case "storage":
		return a.storage(args[1:])
	case "doctor":
		return a.doctor(args[1:])
	case "traffic":
		return a.traffic(args[1:])
	case "sync":
		return a.sync()
	case "token", "password":
		return a.token()
	case "rule":
		return a.rule(args[1:])
	case "allow":
		return a.allow(args[1:])
	case "dns":
		return a.dns(args[1:])
	case "realm":
		return a.realm(args[1:])
	case "service":
		return a.service(args[1:])
	case "update":
		return a.selfUpdate(args[1:])
	case "completion":
		return a.completion(args[1:])
	default:
		return fmt.Errorf("没有这个命令。\n%s", usageText())
	}
}

func (a *app) serve(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	listen := fs.String("listen", "", "以后面板使用的监听地址")
	var apiOpts daemon.APIOptions
	fs.StringVar(&apiOpts.Listen, "api-listen", "", "第三方接口监听地址")
	fs.StringVar(&apiOpts.Origin, "api-origin", "", "外部 HTTPS 地址")
	fs.StringVar(&apiOpts.Cert, "api-cert", "", "接口 TLS 证书文件")
	fs.StringVar(&apiOpts.Key, "api-key", "", "接口 TLS 私钥文件")
	fs.StringVar(&apiOpts.TLSMode, "api-tls", "", "auto 自动生成或 acme 自动申请")
	fs.BoolVar(&apiOpts.AcceptTerms, "api-accept-terms", false, "接受 Let’s Encrypt 订户协议")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("realmctl serve [--listen 0.0.0.0:8686]")
	}
	if err := os.MkdirAll(a.dataDir, 0o700); err != nil {
		return err
	}
	apiOpts.DefaultTLS()
	return daemon.ServeWithAPI(a.dataDir, *listen, apiOpts)
}

func (a *app) panel(args []string) error {
	if len(args) > 0 {
		if args[0] == "account" {
			return a.ownerAccount(args[1:])
		}
		if args[0] == "password" && len(args) == 1 {
			return a.panelPassword()
		}
		if !strings.HasPrefix(args[0], "-") {
			return a.panelService(args)
		}
	}
	fs := flag.NewFlagSet("panel", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	listen := fs.String("listen", "", "面板监听地址")
	var opts panel.Options
	fs.BoolVar(&opts.HTTPS, "https", false, "使用独立的 HTTPS 证书")
	fs.StringVar(&opts.Cert, "cert", "", "PEM 证书")
	fs.StringVar(&opts.Key, "key", "", "PEM 私钥")
	fs.StringVar(&opts.Name, "tls-name", "", "生成自签名证书使用的域名或 IP")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return fmt.Errorf("realmctl panel [--listen 127.0.0.1:8686] [--https] [--tls-name 域名] [--cert 文件 --key 文件]")
	}
	return panel.RunWithOptions(a.dataDir, *listen, opts)
}

func (a *app) token() error {
	fmt.Fprintln(os.Stderr, "临时面板口令在启动时打印。常驻面板可执行 realmctl panel password，固定账号可用 realmctl panel account set 重置。")
	return fmt.Errorf("没有可重复查看的面板密码")
}

func (a *app) status() error {
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		var out map[string]any
		if err := a.call(http.MethodGet, "/api/overview", nil, &out); err != nil {
			return err
		}
		if a.json {
			if v, _ := out["version"].(string); v == "" {
				out["version"] = version.Current()
			}
			return printJSON(out)
		}
		fmt.Printf("版本 %s\n", version.Current())
		if remote, _ := out["version"].(string); remote != "" && remote != version.Current() {
			fmt.Printf("正在跑的服务是 %s\n", remote)
		}
		scheme := "http"
		if out["panel_https"] == true {
			scheme = "https"
		}
		fmt.Printf("面板配置地址 %s://%s（用 realmctl panel status 查看常驻状态）\n", scheme, out["listen"])
		fmt.Printf("数据 %s\n", out["data_dir"])
		running, _ := out["realm_running"].(bool)
		if running {
			fmt.Printf("realm 在转发，pid %v\n", out["realm_pid"])
		} else {
			fmt.Println("realm 没在转发")
		}
		if reload, ok := out["reload"].(map[string]any); ok {
			fmt.Printf("规则更新 %v，%v 个进程\n", reload["mode"], reload["workers"])
		}
		fmt.Printf("防火墙 %v\n", out["firewall_backend"])
		if msg, _ := out["realm_error"].(string); msg != "" {
			fmt.Println(msg)
		}
		if msg, _ := out["firewall_error"].(string); msg != "" {
			fmt.Println(msg)
		}
		if warns, ok := out["warnings"].([]any); ok {
			for _, w := range warns {
				fmt.Println(w)
			}
		}
		return nil
	}
	st, err := a.read()
	if err != nil {
		return fmt.Errorf("守护进程没在跑，也还没有数据。先执行 realmctl serve")
	}
	if a.json {
		// Offline status reads state.json directly, unlike the public overview.
		// Keep its shape for scripts without printing the local control token.
		return printJSON(redactStatus(st))
	}
	fmt.Printf("版本 %s\n", version.Current())
	fmt.Println("守护进程没在跑")
	fmt.Printf("转发 %d 条，白名单 %d 条\n", len(st.Rules), len(st.Allows))
	fmt.Printf("数据 %s\n", a.dataDir)
	return nil
}

func redactStatus(st model.State) model.State {
	st.Settings.Token = ""
	st.Operators = nil
	st.APIReceipts = nil
	st.Callbacks = nil
	st.Servers = append([]model.LinkedServer(nil), st.Servers...)
	for i := range st.Servers {
		st.Servers[i].Certificate = nil
		st.Servers[i].SSH = ""
		st.Servers[i].SSHSession = false
	}
	return st
}

func (a *app) sync() error {
	up, err := a.online()
	if err != nil {
		return err
	}
	if !up {
		return fmt.Errorf("守护进程没在跑。先执行 realmctl serve")
	}
	var out map[string]any
	if err := a.call(http.MethodPost, "/api/sync", map[string]any{}, &out); err != nil {
		return err
	}
	if a.json {
		return printJSON(out)
	}
	fwErr, _ := out["firewall_error"].(string)
	realmErr, _ := out["realm_error"].(string)
	if fwErr == "" && realmErr == "" {
		fmt.Println("已同步")
	} else {
		fmt.Println("同步未完全生效")
		if fwErr != "" {
			fmt.Println("防火墙：" + fwErr)
		}
		if realmErr != "" {
			fmt.Println("realm：" + realmErr)
		}
	}
	return nil
}

func (a *app) rule(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法：realmctl rule list|add|rm|enable|disable")
	}
	switch args[0] {
	case "list", "ls":
		return a.ruleList()
	case "add":
		return a.ruleAdd(args[1:])
	case "rm", "delete":
		if len(args) < 2 {
			return fmt.Errorf("用法：realmctl rule rm 规则ID")
		}
		return a.mutate(http.MethodDelete, "/api/rules/"+args[1], nil, func(st *model.State) error {
			return ops.DeleteRule(st, args[1])
		})
	case "enable":
		return a.setRule(args, true)
	case "disable":
		return a.setRule(args, false)
	default:
		return fmt.Errorf("没有这个规则子命令")
	}
}

// A service that predates the PATCH endpoint only accepts complete records.
var errMethodNotAllowed = errors.New("服务不支持这个操作")

func (a *app) patchEnabled(path string, enabled bool) error {
	return a.call(http.MethodPatch, path, map[string]bool{"enabled": enabled}, nil)
}

func (a *app) setRule(args []string, enabled bool) error {
	if len(args) < 2 {
		return fmt.Errorf("用法：realmctl rule enable|disable 规则ID")
	}
	id := args[1]
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		if err := a.patchEnabled("/api/rules/"+id, enabled); !errors.Is(err, errMethodNotAllowed) {
			return err
		}
		st, err := a.read()
		if err != nil {
			return err
		}
		var cur model.Rule
		found := false
		for _, rule := range st.Rules {
			if rule.ID == id {
				cur = rule
				found = true
			}
		}
		if !found {
			return fmt.Errorf("没有这条转发")
		}
		in := ruleBody(cur)
		in.Enabled = &enabled
		return a.call(http.MethodPut, "/api/rules/"+id, in, nil)
	}
	_, err = a.update(func(st *model.State) error {
		_, err := ops.SetRuleEnabled(st, id, enabled)
		return err
	})
	if err != nil {
		return err
	}
	fmt.Println("已保存。守护进程没在跑，执行 realmctl serve 后才会生效。")
	return nil
}

func (a *app) ruleList() error {
	var rules []model.Rule
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		var out struct {
			Rules []model.Rule `json:"rules"`
		}
		if err := a.call(http.MethodGet, "/api/rules", nil, &out); err != nil {
			return err
		}
		rules = out.Rules
	} else {
		st, err := a.read()
		if err != nil {
			return err
		}
		rules = st.Rules
	}
	if a.json {
		return printJSON(rules)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\t名称\t监听\t下一跳\t协议\t启用")
	for _, rule := range rules {
		on := "否"
		if rule.Enabled {
			on = "是"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
			rule.ID, rule.Name,
			net.JoinHostPort(rule.ListenAddr, strconv.Itoa(rule.ListenPort)),
			net.JoinHostPort(rule.RemoteHost, strconv.Itoa(rule.RemotePort)),
			protoText(rule.TCP, rule.UDP), on)
	}
	return w.Flush()
}

func (a *app) ruleAdd(args []string) error {
	fs := flag.NewFlagSet("rule add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	listen := fs.String("listen", "", "")
	remote := fs.String("remote", "", "")
	name := fs.String("name", "", "")
	remark := fs.String("remark", "", "")
	tcp := fs.Bool("tcp", true, "")
	udp := fs.Bool("udp", true, "")
	if err := fs.Parse(args); err != nil || *listen == "" || *remote == "" {
		return fmt.Errorf("用法：realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.2:8443 [--name 名称] [--tcp=false] [--udp=false] [--remark 备注]")
	}
	host, port, err := ops.ParseListen(*listen)
	if err != nil {
		return err
	}
	rhost, rport, err := ops.ParseRemote(*remote)
	if err != nil {
		return err
	}
	enabled := true
	in := ops.RuleIn{
		Name: *name, Enabled: &enabled, ListenAddr: host, ListenPort: port,
		RemoteHost: rhost, RemotePort: rport, TCP: tcp, UDP: udp, Remark: *remark,
	}
	var created model.Rule
	if err := a.mutateJSON(http.MethodPost, "/api/rules", in, &created, func(st *model.State) error {
		rule, err := ops.AddRule(st, in)
		created = rule
		return err
	}); err != nil {
		return err
	}
	if a.json {
		return printJSON(created)
	}
	if created.ID != "" {
		fmt.Println(created.ID)
	}
	return nil
}

func (a *app) allow(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法：realmctl allow list|add|rm|enable|disable")
	}
	switch args[0] {
	case "list", "ls":
		return a.allowList()
	case "add":
		return a.allowAdd(args[1:])
	case "rm", "delete":
		if len(args) < 2 {
			return fmt.Errorf("用法：realmctl allow rm ID")
		}
		return a.mutate(http.MethodDelete, "/api/allows/"+args[1], nil, func(st *model.State) error {
			return ops.DeleteAllow(st, args[1])
		})
	case "enable":
		return a.setAllow(args, true)
	case "disable":
		return a.setAllow(args, false)
	default:
		return fmt.Errorf("没有这个白名单子命令")
	}
}

func (a *app) allowAdd(args []string) error {
	remark, pos := takeRemark(args)
	if len(pos) < 2 {
		return fmt.Errorf("用法：realmctl allow add ip|cidr|domain 值 [--remark 备注]")
	}
	enabled := true
	in := ops.AllowIn{Kind: pos[0], Value: pos[1], Enabled: &enabled, Remark: remark}
	var created model.Allow
	if err := a.mutateJSON(http.MethodPost, "/api/allows", in, &created, func(st *model.State) error {
		item, err := ops.AddAllow(st, in)
		created = item
		return err
	}); err != nil {
		return err
	}
	if a.json {
		return printJSON(created)
	}
	if created.ID != "" {
		fmt.Println(created.ID)
	}
	return nil
}

func (a *app) allowList() error {
	var items []model.Allow
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		var out struct {
			Allows []model.Allow `json:"allows"`
		}
		if err := a.call(http.MethodGet, "/api/allows", nil, &out); err != nil {
			return err
		}
		items = out.Allows
	} else {
		st, err := a.read()
		if err != nil {
			return err
		}
		items = st.Allows
	}
	if a.json {
		return printJSON(items)
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\t类型\t值\t解析\t启用")
	for _, item := range items {
		on := "否"
		if item.Enabled {
			on = "是"
		}
		resolved := strings.Join(item.Resolved, ",")
		if item.ResolveError != "" {
			if resolved != "" {
				resolved += "（" + item.ResolveError + "）"
			} else {
				resolved = item.ResolveError
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", item.ID, item.Kind, item.Value, resolved, on)
	}
	return w.Flush()
}

func (a *app) dns(args []string) error {
	if len(args) == 0 || args[0] == "list" || args[0] == "ls" {
		return a.dnsList()
	}
	switch args[0] {
	case "set":
		return a.dnsSet(args[1:])
	case "interval":
		return a.dnsInterval(args[1:])
	default:
		return fmt.Errorf("用法：realmctl dns\n      realmctl dns set 119.29.29.29 223.5.5.5\n      realmctl dns interval 60")
	}
}

func (a *app) dnsList() error {
	view, err := a.dnsView()
	if err != nil {
		return err
	}
	if a.json {
		return printJSON(view)
	}
	fmt.Printf("DNS  %s\n", strings.Join(view.Nameservers, "  "))
	fmt.Printf("间隔  %d 秒\n", view.Interval)
	return nil
}

func (a *app) dnsSet(args []string) error {
	servers := splitServers(args)
	if len(servers) == 0 {
		return fmt.Errorf("用法：realmctl dns set 119.29.29.29 223.5.5.5")
	}
	in := ops.SettingsIn{Nameservers: servers}
	if err := a.saveSettings(in); err != nil {
		return err
	}
	return a.dnsList()
}

func (a *app) dnsInterval(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("用法：realmctl dns interval 60")
	}
	n, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("间隔要是秒数")
	}
	in := ops.SettingsIn{DNSIntervalSec: &n}
	if err := a.saveSettings(in); err != nil {
		return err
	}
	return a.dnsList()
}

type dnsSettings struct {
	Nameservers []string `json:"nameservers"`
	Interval    int      `json:"dns_interval_sec"`
}

func (a *app) dnsView() (dnsSettings, error) {
	up, err := a.online()
	if err != nil {
		return dnsSettings{}, err
	}
	if up {
		var out dnsSettings
		if err := a.call(http.MethodGet, "/api/settings", nil, &out); err != nil {
			return dnsSettings{}, err
		}
		return out, nil
	}
	st, err := a.read()
	if err != nil {
		return dnsSettings{}, fmt.Errorf("守护进程没在跑，也还没有数据。先执行 realmctl serve")
	}
	return dnsSettings{Nameservers: st.Settings.Nameservers, Interval: st.Settings.DNSIntervalSec}, nil
}

func (a *app) saveSettings(in ops.SettingsIn) error {
	return a.mutateJSON(http.MethodPut, "/api/settings", in, nil, func(st *model.State) error {
		_, err := ops.UpdateSettings(st, in)
		return err
	})
}

func splitServers(args []string) []string {
	var out []string
	for _, arg := range args {
		for _, part := range strings.FieldsFunc(arg, func(r rune) bool {
			return r == ',' || r == ';'
		}) {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}

func (a *app) setAllow(args []string, enabled bool) error {
	if len(args) < 2 {
		return fmt.Errorf("用法：realmctl allow enable|disable ID")
	}
	id := args[1]
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		if err := a.patchEnabled("/api/allows/"+id, enabled); !errors.Is(err, errMethodNotAllowed) {
			return err
		}
		st, err := a.read()
		if err != nil {
			return err
		}
		var cur model.Allow
		found := false
		for _, item := range st.Allows {
			if item.ID == id {
				cur = item
				found = true
			}
		}
		if !found {
			return fmt.Errorf("没有这条白名单")
		}
		in := ops.AllowIn{Kind: cur.Kind, Value: cur.Value, Remark: cur.Remark, Enabled: &enabled}
		return a.call(http.MethodPut, "/api/allows/"+id, in, nil)
	}
	if _, err := a.update(func(st *model.State) error {
		_, err := ops.SetAllowEnabled(st, id, enabled)
		return err
	}); err != nil {
		return err
	}
	fmt.Println("已保存。守护进程没在跑，执行 realmctl serve 后才会生效。")
	return nil
}

func (a *app) realm(args []string) error {
	if len(args) == 0 || args[0] != "install" {
		return fmt.Errorf("用法：realmctl realm install")
	}
	exe, err := paths.ExePath()
	if err != nil {
		return err
	}
	dest, err := install.DownloadRealm(context.Background(), filepath.Dir(exe))
	if err != nil {
		return err
	}
	fmt.Println("已放入", dest)
	return nil
}

func (a *app) selfUpdate(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("用法：realmctl update")
	}
	exe, err := paths.ExePath()
	if err != nil {
		return err
	}
	res, err := install.UpdateSelf(context.Background(), exe)
	if err != nil {
		return err
	}
	version := res.Version
	if version == "" {
		version = "最新版本"
	}
	if res.Same {
		fmt.Printf("已经是 %s\n", version)
		return nil
	}
	fmt.Printf("已换成 %s\n", version)
	if !install.ServiceUnitInstalled() {
		fmt.Println("这次执行用的还是旧程序。前台的 serve 要重新开。")
		return nil
	}
	return a.offerServiceRestart()
}

func (a *app) offerServiceRestart() error {
	fi, err := os.Stdin.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		fmt.Println("这次执行用的还是旧程序。要换上这一版：sudo systemctl restart realmctl")
		return nil
	}
	if install.ServiceActive() {
		fmt.Fprint(os.Stderr, "转发还在用旧程序。现在重启 realmctl？[Y/n] ")
	} else {
		fmt.Fprint(os.Stderr, "realmctl 服务没在跑。现在启动？[Y/n] ")
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if !wantRestart(line) {
		fmt.Println("没有重启。要换上这一版：sudo systemctl restart realmctl")
		return nil
	}
	if err := install.RestartService(); err != nil {
		return fmt.Errorf("%w。可以执行 sudo systemctl restart realmctl", err)
	}
	fmt.Println("已重启 realmctl")
	return nil
}

func wantRestart(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "", "y", "yes", "是":
		return true
	default:
		return false
	}
}

func (a *app) service(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("用法：realmctl service install|ensure|uninstall")
	}
	exe, err := paths.ExePath()
	if err != nil {
		return err
	}
	switch args[0] {
	case "ensure":
		return a.ensureCore(exe, args[1:])
	case "install":
		if err := install.InstallService(exe, a.dataDir); err != nil {
			return err
		}
		fmt.Println("已写入并启动 systemd 服务 realmctl")
		return nil
	case "uninstall":
		if err := install.UninstallService(a.dataDir); err != nil {
			return err
		}
		fmt.Println("已停用 systemd 服务。数据还在", a.dataDir)
		return nil
	default:
		return fmt.Errorf("用法：realmctl service install|ensure|uninstall")
	}
}

func (a *app) mutate(method, path string, body any, direct func(*model.State) error) error {
	return a.mutateJSON(method, path, body, nil, direct)
}

func (a *app) mutateJSON(method, path string, body any, dest any, direct func(*model.State) error) error {
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		return a.call(method, path, body, dest)
	}
	if _, err := a.update(direct); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "已保存。守护进程没在跑，执行 realmctl serve 后才会生效。")
	return nil
}

func (a *app) update(fn func(*model.State) error) (*store.Store, error) {
	lock, err := paths.LockWithin(a.dataDir, 2*time.Second)
	if err != nil {
		return nil, fmt.Errorf("没有写入：%w", err)
	}
	defer lock.Close()
	st, err := store.Open(a.dataDir)
	if err != nil {
		return nil, err
	}
	if err := st.Update(fn); err != nil {
		return nil, err
	}
	return st, nil
}

func (a *app) read() (model.State, error) {
	raw, err := os.ReadFile(filepath.Join(a.dataDir, "state.json"))
	if err != nil {
		if os.IsNotExist(err) {
			st, openErr := store.Open(a.dataDir)
			if openErr != nil {
				return model.State{}, openErr
			}
			return st.Snapshot(), nil
		}
		return model.State{}, err
	}
	var st model.State
	if err := json.Unmarshal(raw, &st); err != nil {
		return model.State{}, err
	}
	model.Normalize(&st)
	return st, nil
}

func (a *app) online() (bool, error) {
	if _, err := a.read(); err != nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+daemon.ControlListen+"/api/health", nil)
	if err != nil {
		return false, nil
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		if isTimeout(err) {
			return false, fmt.Errorf("控制接口没有及时响应")
		}
		return false, nil
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK, nil
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func (a *app) call(method, path string, body any, dest any) error {
	st, err := a.read()
	if err != nil {
		return err
	}
	var buf io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		buf = bytes.NewReader(raw)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, "http://"+daemon.ControlListen+path, buf)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+st.Settings.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("连不上本机控制接口，请先启动 realmctl serve：%w", err)
	}
	defer res.Body.Close()
	limit := int64(1 << 20)
	if path == "/api/metrics" || path == "/api/traffic" {
		limit = 8 << 20
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > limit {
		return errors.New("控制接口返回的数据过大，请按范围查询")
	}
	if res.StatusCode == http.StatusMethodNotAllowed && method == http.MethodPatch {
		return errMethodNotAllowed
	}
	if res.StatusCode >= 300 {
		var er struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &er)
		if er.Error == "" {
			er.Error = strings.TrimSpace(string(raw))
		}
		return fmt.Errorf("%s", er.Error)
	}
	if dest != nil && len(raw) > 0 {
		return json.Unmarshal(raw, dest)
	}
	return nil
}

func ruleBody(rule model.Rule) ops.RuleIn {
	enabled := rule.Enabled
	tcp := rule.TCP
	udp := rule.UDP
	return ops.RuleIn{
		Name: rule.Name, Enabled: &enabled, ListenAddr: rule.ListenAddr, ListenPort: rule.ListenPort,
		RemoteHost: rule.RemoteHost, RemotePort: rule.RemotePort, TCP: &tcp, UDP: &udp, Remark: rule.Remark,
	}
}

func protoText(tcp, udp bool) string {
	switch {
	case tcp && udp:
		return "tcp+udp"
	case tcp:
		return "tcp"
	case udp:
		return "udp"
	default:
		return ""
	}
}

func takeRemark(args []string) (string, []string) {
	var remark string
	var pos []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--remark" && i+1 < len(args) {
			remark = args[i+1]
			i++
			continue
		}
		pos = append(pos, args[i])
	}
	return remark, pos
}

func printJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func extractGlobal(args []string) (data string, jsonOut bool, rest []string) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--json":
			jsonOut = true
		case "--data":
			if i+1 < len(args) {
				i++
				data = args[i]
			}
		default:
			rest = append(rest, args[i])
		}
	}
	return data, jsonOut, rest
}

func isVersionArg(s string) bool {
	return s == "version" || s == "--version" || s == "-v"
}

func usageText() string {
	return fmt.Sprintf("realmctl %s\n%s", version.Current(), usage)
}

const usage = `用法
  realmctl version
      看当前这个程序的版本。--version 一样。
  realmctl serve [--api-listen IP:端口 --api-origin https://域名 [--api-tls auto|acme [--api-accept-terms] | --api-cert 证书 --api-key 私钥]]
      一直跑转发、域名解析和防火墙。不打开网页。
  realmctl panel [--listen 127.0.0.1:8686] [--https] [--tls-name 域名] [--cert 文件 --key 文件]
      手动打开面板。终端打印这次的地址和随机密码。Ctrl+C 关掉，密码同时失效。
  realmctl panel install|configure [--listen 127.0.0.1:8686] [--https] [--tls-name 域名 | --cert 证书 --key 私钥]
  realmctl panel start|stop|restart|status|enable|disable|uninstall|password
  realmctl panel account status|set 账号 [--password-stdin]|disable
  realmctl api status|ca|cert|cancel|disable|enable [--listen IP:端口 --origin https://域名 [--tls auto|acme [--accept-terms] | --cert 证书 --key 私钥]]
  realmctl mfa status|enable|disable [owner|账号 ID]
      配置临时面板的 TOTP 登录验证，密钥只在本机交互终端显示。
  realmctl app list | grant | update | pause | resume | rotate | revoke | webhook | audit | pending | approve | deny
      管理第三方接口与 OAuth 授权。详细参数见 realmctl app help。
  realmctl peer list
      列出本机管理的服务器与授权的管理端。
  realmctl peer name [名称|--reset]
      查看或设置本机显示名称，用 --reset 恢复系统主机名。
  realmctl peer listen 10.0.0.2:8688
      被控端开启 TLS 管理监听。关闭用 realmctl peer off。
  realmctl peer invite [--manage] [--address 10.0.0.2:8688]
      生成一次性配对码。默认只读，--manage 允许管理转发。取消未使用的配对码用 realmctl peer cancel。
  realmctl peer receive [--address 管理端地址]
      在管理端生成接收码。被控端主动连接时使用。
  realmctl peer reverse [--manage] [--name 名称]
      在被控端粘贴接收码，默认只读，--manage 允许管理本机。
  realmctl peer connect [--name 名称] [--ssh 清单主机]
      从标准输入读取配对码，在本机面板中加入对端。
  realmctl peer revoke 管理端ID
      撤销对方管理本机的权限。仅移除本机保存的连接用 realmctl peer remove 服务器ID。
  realmctl status
      看版本、转发服务是否在跑、realm 是否在转发。程序文件和服务里的版本不一样时，两行都打出来。
  realmctl sync
      立刻重新解析来源域名，并按当前规则重写 realm 和防火墙。
  realmctl rule list
      列出转发。每条是本机监听端口到下一跳。
  realmctl rule add --listen 0.0.0.0:443 --remote 10.0.0.2:8443 [--name 名称] [--tcp=false] [--udp=false] [--remark 备注]
      新增一条转发。监听端口就是要放开的端口，不用再单独加端口白名单。TCP 和 UDP 默认都开。
  realmctl rule rm 规则ID
      删除一条转发，并停掉对应端口。
  realmctl rule enable 规则ID
      重新启用一条转发。
  realmctl rule disable 规则ID
      暂时停用一条转发，规则还留着。
  realmctl allow list
      列出来源 IP、网段和来源域名。域名会带上最近解析出的地址。
  realmctl allow add ip 203.0.113.8 [--remark 备注]
      放行一个来源 IP。
  realmctl allow add cidr 203.0.113.0/24 [--remark 备注]
      放行一个来源网段。
  realmctl allow add domain home.example.com [--remark 备注]
      放行一个来源域名。程序按间隔解析，IP 变了就改防火墙。解析失败时继续放行上次成功的地址。
  realmctl allow rm ID
      删一条白名单。
  realmctl allow enable ID
      重新启用一条白名单。
  realmctl allow disable ID
      暂时停用一条白名单，条目还留着。
  realmctl reload [auto|ports|single]
      查看或更改规则更新方式。切换实际运行方式会重启转发。
  realmctl dns
      看现在用的 DNS，以及来源域名的解析间隔。
  realmctl dns set 119.29.29.29 223.5.5.5
      换成这些 DNS。来源域名和 realm 的下一跳域名都用这份名单。默认是腾讯 119.29.29.29 和阿里 223.5.5.5。
  realmctl dns interval 60
      改来源域名的解析间隔，单位秒，最短 15。
  realmctl storage [--json]
      查看磁盘剩余空间、日志和历史数据占用。
  realmctl doctor [--install] [--json]
      检查系统、转发工具及计量能力。指定 --install 后才安装所缺依赖。
  realmctl ssh allow [--name] 别名 用户@主机:端口 [--password | --password-stdin | --identity-file 文件 | --system] [--via 跳板] [--replace]
    也可使用 别名=用户@主机:端口。自动化需 --fingerprint SHA256:…，加密私钥请指定 --passphrase。
  realmctl ssh allow --alias 别名 --host 地址 [--user 账号] [--port 端口] [--password]
  realmctl ssh allow --batch 主机别名 [用户@主机:端口 …]
  realmctl ssh fingerprint [--via 跳板] 用户@主机:端口
      --password 在本机安全提示中输入。管道使用 --password-stdin --fingerprint SHA256:…，不要把密码放进命令行。
  realmctl ssh list [--details] | remove 主机别名
  realmctl ssh jump [目标机 前置机] | direct 目标机
  realmctl ssh test 主机别名
  realmctl ssh check 主机别名 …
  realmctl ssh adopt [--pair keep|read|manage] [--dry-run | --confirm] [--parallel 1-3] 主机别名 …
      预览现有服务，确认后原地升级。默认保留原授权，只有 --confirm 执行接管。
  realmctl ssh upgrade [--dry-run] [--version current|latest|vX.Y.Z] [--parallel 1-3] 主机别名 …
  realmctl ssh rollback [--dry-run] [--parallel 1-3] 主机别名 …
  realmctl ssh status [--refresh]
      受管服务器按顺序先验证首台，失败时尝试还原该机。--refresh 只查询结果。
  realmctl ssh install [--manage] [--meter] [--deps] [--group 名称] 主机别名 …
  ` + trafficUsage + `
  realmctl realm install
      下载官方 realm 到程序旁边的 realm 文件。
  realmctl service install
      把 realmctl serve 写成开机自启。不移动程序，也不打开面板。
  realmctl service ensure [--restart]
      检查路径并启用相同的核心服务，不覆盖其他安装。
  realmctl service uninstall
      取消开机自启并停掉转发服务。data/ 里的规则还在。
  realmctl update
      下载最新的 realmctl 并换掉当前这个程序。data/ 不动。已经装了 systemd 服务时，会询问是否马上重启，直接回车就是重启。
  realmctl completion bash
      打印 bash 补全脚本。
  realmctl completion install
      把 bash 补全写进家目录。然后 source ~/.bashrc，或重新登录。

所有命令都可以在前面加 --data 目录，或事先设置环境变量 REALMCTL_DATA。
不写时，数据在可执行文件旁边的 data/，里面是 state.json。
list、status、sync 可以加 --json，输出给脚本用。
改防火墙、监听 1024 以下端口时用 root。程序留在下载目录，不必装进系统目录。
`
