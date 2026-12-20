package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"realmctl/internal/console"
	"realmctl/internal/install"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/panel"
	"realmctl/internal/paths"
	"realmctl/internal/version"
)

type serviceInfo struct {
	Core     install.UnitState      `json:"core"`
	Panel    install.UnitState      `json:"panel"`
	Web      console.Web            `json:"web"`
	Revision string                 `json:"web_revision"`
	API      console.ListenerStatus `json:"api"`
	Problem  string                 `json:"problem"`
	Version  string                 `json:"version"`
}

func (a *app) services() (serviceInfo, bool, error) {
	var view serviceInfo
	online, err := a.online()
	if err != nil {
		return view, false, err
	}
	if online {
		err = a.call(http.MethodGet, "/api/services", nil, &view)
		if err != nil || view.Revision == "" {
			return view, true, errors.New("当前核心服务不支持此设置或数据目录不匹配，请核对服务版本与 --data 后重试")
		}
		return view, true, nil
	}
	st, err := a.read()
	if err != nil {
		return view, false, err
	}
	view.Web = console.PanelConfig(st)
	view.Revision = console.Revision(view.Web)
	view.Core = install.UnitStatus(context.Background(), false)
	view.Panel = install.UnitStatus(context.Background(), true)
	opts, err := console.ReadListener(a.dataDir)
	if err != nil {
		view.API.Problem = err.Error()
	}
	view.API.Config = opts
	view.API.Revision = console.Revision(opts)
	return view, false, nil
}

func panelURL(p console.Web) string {
	scheme := "http"
	if p.HTTPS {
		scheme = "https"
	}
	return scheme + "://" + p.Listen
}
func (a *app) panelService(args []string) error {
	action := args[0]
	ensureOnly := false
	if action == "run" && len(args) == 1 {
		root, err := os.Lstat(filepath.Dir(console.LoginFile))
		if err != nil || !root.IsDir() || root.Mode().Perm()&0077 != 0 || os.Geteuid() != 0 {
			return errors.New("常驻服务需要 systemd 的私有运行目录，临时启动请使用 realmctl panel")
		}
		return panel.RunManaged(a.dataDir, "", panel.Options{})
	}
	if action == "status" && len(args) == 1 {
		view, online, err := a.services()
		if err != nil {
			return err
		}
		acct, err := console.Account(a.dataDir)
		if err != nil {
			return err
		}
		if a.json {
			return printJSON(map[string]any{"panel": view.Panel, "account": acct, "web": view.Web, "core_online": online, "problem": view.Problem})
		}
		fmt.Println("面板配置", panelURL(view.Web))
		fmt.Printf("常驻面板 %s  开机自启 %t  核心在线 %t\n", view.Panel.State, view.Panel.Enabled, online)
		if acct.Enabled {
			fmt.Println("管理员账号", acct.Username)
		} else if view.Panel.Active {
			fmt.Println("面板口令请在可信终端执行 realmctl panel password 查看")
		}
		if view.Problem != "" {
			fmt.Println(view.Problem)
		}
		return nil
	}
	if !slices.Contains([]string{"install", "configure", "start", "stop", "restart", "enable", "disable", "uninstall"}, action) {
		return errors.New("用法：realmctl panel install|configure|start|stop|restart|enable|disable|status|uninstall|account|password")
	}
	if action == "install" || action == "configure" {
		if action == "install" && (!install.SystemdAvailable() || os.Geteuid() != 0) {
			return errors.New("安装常驻面板需要 Linux systemd 和 root 权限")
		}
		view, online, err := a.services()
		if err != nil {
			return err
		}
		web := view.Web
		flags := flag.NewFlagSet("panel", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		flags.StringVar(&web.Listen, "listen", web.Listen, "监听地址")
		flags.BoolVar(&web.HTTPS, "https", web.HTTPS, "启用 HTTPS")
		flags.StringVar(&web.Name, "tls-name", web.Name, "自签名域名")
		flags.StringVar(&web.Cert, "cert", web.Cert, "证书")
		flags.StringVar(&web.Key, "key", web.Key, "私钥")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return errors.New("用法：realmctl panel install|configure [--listen IP:端口] [--https] [--tls-name 域名 | --cert 证书 --key 私钥]")
		}
		given := map[string]bool{}
		flags.Visit(func(f *flag.Flag) { given[f.Name] = true })
		if given["cert"] != given["key"] || given["tls-name"] && given["cert"] || given["https"] && !web.HTTPS && (given["cert"] || given["tls-name"]) {
			return errors.New("请选择自签名名称或成对的证书与私钥，不能同时关闭 HTTPS")
		}
		flags.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "https":
				if f.Value.String() == "false" {
					web.Name, web.Cert, web.Key = "", "", ""
				}
			case "cert", "key":
				if f.Value.String() != "" {
					web.HTTPS = true
					web.Name = ""
				}
			case "tls-name":
				if f.Value.String() != "" {
					web.HTTPS = true
					web.Cert, web.Key = "", ""
				}
			}
		})
		ensureOnly = action == "install" && web == view.Web
		if online {
			err = a.call("PUT", "/api/services/web", map[string]any{"config": web, "confirm": true, "revision": view.Revision}, nil)
		} else {
			_, err = a.update(func(st *model.State) error {
				if console.Revision(console.PanelConfig(*st)) != view.Revision {
					return console.ErrChanged
				}
				opts, e := console.ReadListener(a.dataDir)
				if e != nil {
					return e
				}
				if !opts.Off() {
					_, port, e := ops.ParseListen(opts.Listen)
					if e != nil {
						return e
					}
					st.IntegrationPort = port
				}
				return web.Apply(st)
			})
		}
		if err != nil {
			return err
		}
		if action == "configure" {
			fmt.Println("已保存", panelURL(web), "重启面板后生效")
			return nil
		}
	} else if len(args) != 1 {
		return errors.New("此面板操作不接受额外参数")
	}
	exe, err := paths.ExePath()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	verb := action
	if ensureOnly {
		verb = "ensure"
	}
	if err = install.PanelAction(ctx, verb, exe, a.dataDir); err != nil {
		return err
	}
	if a.json {
		return printJSON(install.UnitStatus(ctx, true))
	}
	fmt.Println("面板服务操作已完成", action)
	if action == "install" || action == "start" || action == "restart" {
		if st, err := a.read(); err == nil {
			fmt.Println("访问地址", panelURL(console.PanelConfig(st)))
		}
		fmt.Println("未设置固定管理员时，可用 sudo ./realmctl panel password 查看本次临时口令。")
	}
	return nil
}

func (a *app) publicAPI(args []string) error {
	const usage = "用法：realmctl api status|ca|cert|cancel|disable|enable [--listen IP:端口 --origin https://域名 [--tls auto|acme [--accept-terms] | --cert 证书 --key 私钥]]"
	if len(args) == 0 {
		args = []string{"status"}
	}
	view, up, err := a.services()
	if err != nil {
		return err
	}
	status := view.API
	switch args[0] {
	case "status":
		if len(args) != 1 {
			return errors.New(usage)
		}
	case "ca", "cert":
		if len(args) != 1 {
			return errors.New(usage)
		}
		if status.TLS == nil || !status.Active {
			return errors.New("请先启动使用 HTTPS 的独立 API")
		}
		value, fp := status.TLS.Certificate, status.TLS.Fingerprint
		if args[0] == "ca" {
			value, fp = status.TLS.CA, status.TLS.CAFingerprint
			if value == "" {
				return errors.New("仅自动生成的 API 证书提供本地 CA")
			}
		}
		if a.json {
			return printJSON(map[string]string{"pem": value, "fingerprint": fp})
		}
		fmt.Print(value)
		return nil
	case "cancel":
		if len(args) != 1 {
			return errors.New(usage)
		}
		if !up || status.Pending == nil {
			return errors.New("没有正在进行的证书申请")
		}
		var updated console.ListenerStatus
		if err = a.call("POST", "/api/services/api/cancel", map[string]any{"confirm": true, "revision": status.Revision}, &updated); err != nil {
			return err
		}
		status = updated
	case "enable", "disable":
		opts := status.Config
		if args[0] == "disable" {
			if len(args) != 1 {
				return errors.New(usage)
			}
			opts.Disabled = true
		} else {
			opts.Disabled = false
			if len(args) > 1 {
				opts = console.Listener{}
				fs := flag.NewFlagSet("api", flag.ContinueOnError)
				fs.SetOutput(io.Discard)
				fs.StringVar(&opts.Listen, "listen", "", "监听 IP 和端口")
				fs.StringVar(&opts.Origin, "origin", "", "对外 HTTPS 地址")
				fs.StringVar(&opts.Cert, "cert", "", "证书")
				fs.StringVar(&opts.Key, "key", "", "私钥")
				fs.StringVar(&opts.TLSMode, "tls", "", "auto 自动生成或 acme 自动申请")
				fs.BoolVar(&opts.AcceptTerms, "accept-terms", false, "接受 Let’s Encrypt 订户协议")
				if fs.Parse(args[1:]) != nil || fs.NArg() != 0 {
					return errors.New(usage)
				}
				opts.DefaultTLS()
			}
			if strings.TrimSpace(opts.Listen) == "" || opts.Origin == "" {
				return errors.New(usage)
			}
		}
		if up {
			if !opts.Disabled && opts.TLSMode != "" && !status.ManagedTLS {
				return errors.New("请先重启新版核心服务以支持证书管理")
			}
			var updated console.ListenerStatus
			err = a.call("PUT", "/api/services/api", map[string]any{"config": opts, "confirm": true, "revision": status.Revision}, &updated)
			status = updated
		} else {
			lock, e := paths.LockWithin(a.dataDir, 2*time.Second)
			if e != nil {
				return e
			}
			defer lock.Close()
			st, e := a.read()
			if e != nil {
				return e
			}
			prev, e := console.ReadListener(a.dataDir)
			if e != nil {
				return e
			}
			if console.Revision(prev) != status.Revision {
				return console.ErrChanged
			}
			if _, e = opts.Port(st); e != nil {
				return e
			}
			if opts.TLSMode == "" {
				if _, e = opts.TLS(); e != nil {
					return e
				}
			}
			err = console.SaveListener(a.dataDir, opts)
			status = console.ListenerStatus{Config: opts, Revision: console.Revision(opts)}
		}
		if err != nil {
			return err
		}
	default:
		return errors.New(usage)
	}
	if a.json {
		return printJSON(status)
	}
	switch {
	case status.Pending != nil:
		fmt.Println("正在申请可信证书", status.Pending.Origin, "。请稍后执行 realmctl api status 查看结果。")
	case status.Problem != "":
		fmt.Println("接口异常", status.Problem)
	case status.Config.Off():
		fmt.Println("独立第三方 API 已关闭")
	case status.Active:
		fmt.Println("独立第三方 API 正在运行", status.Config.Listen, status.Config.Origin)
	default:
		fmt.Println("已保存独立第三方 API 配置，启动核心服务后生效", status.Config.Listen)
	}
	if info := status.TLS; info != nil && status.Active {
		fmt.Println("证书", info.Mode, "到期", info.Expires.Format(time.RFC3339))
		fmt.Println("服务证书 SHA-256", info.Fingerprint)
		if info.CA != "" {
			fmt.Println("本地 CA SHA-256", info.CAFingerprint)
			fmt.Println("使用 realmctl api ca > realmctl-api-ca.pem 导出公开 CA，供调用方核对并信任。")
		}
		if status.Renewing {
			fmt.Println("正在续期")
		}
	}
	if status.TLSProblem != "" {
		fmt.Println("证书提示", status.TLSProblem)
	}
	if status.RetryAt != nil {
		fmt.Println("下次重试", status.RetryAt.Format(time.RFC3339))
	}
	if status.Flags {
		fmt.Println("由 serve 启动参数管理")
	}
	return nil
}

func (a *app) ensureCore(exe string, args []string) error {
	restart := len(args) == 1 && args[0] == "--restart"
	if len(args) > 0 && !restart {
		return errors.New("用法：realmctl service ensure [--restart]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := install.EnsureService(ctx, exe, a.dataDir, restart); err != nil {
		return err
	}
	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(filepath.Join(a.dataDir, "state.json")); e == nil {
			var status serviceInfo
			if a.call("GET", "/api/services", nil, &status) == nil && status.Revision != "" {
				if status.Version != version.Current() {
					return errors.New("程序已更新，运行中的核心服务仍为旧版本。请在维护窗口重启服务后再启用面板或 API")
				}
				fmt.Println("核心服务已就绪", status.Version)
				return nil
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	return errors.New("未检测到新版控制接口。请核对数据目录和服务状态，若仍为旧版请在维护窗口重启后重试")
}
