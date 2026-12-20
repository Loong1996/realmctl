package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"

	"realmctl/internal/store"
)

const (
	panelService = "realmctl-panel.service"
	unitDir      = "/etc/systemd/system"
	generated    = "# Managed by realmctl panel install v1\n"
)

type UnitState struct {
	Installed bool   `json:"installed"`
	Enabled   bool   `json:"enabled"`
	Active    bool   `json:"active"`
	State     string `json:"state"`
	Managed   bool   `json:"managed"`
	Systemd   bool   `json:"systemd"`
}

func SystemdAvailable() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	fi, err := os.Stat("/run/systemd/system")
	_, pathErr := exec.LookPath("systemctl")
	return err == nil && fi.IsDir() && pathErr == nil
}

func panelUnit(exe, dir string) (string, error) {
	for _, path := range []string{exe, dir} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.IndexFunc(path, unicode.IsControl) >= 0 || strings.ContainsAny(path, `%$"'\`) || strings.TrimSpace(path) != path {
			return "", errors.New("服务路径须为绝对路径，不能包含控制字符、引号、反斜杠、% 或 $")
		}
	}
	return generated + `[Unit]
Description=realmctl Web Panel
Requires=realmctl.service
After=realmctl.service
PartOf=realmctl.service

[Service]
Type=notify
NotifyAccess=main
TimeoutStartSec=20s
WorkingDirectory=` + filepath.Dir(exe) + `
ExecStart=` + systemdArg(exe) + " panel run --data " + systemdArg(dir) + `
RuntimeDirectory=realmctl-panel
RuntimeDirectoryMode=0700
UMask=0077
NoNewPrivileges=yes
Restart=on-failure
RestartSec=4s

[Install]
WantedBy=multi-user.target
`, nil
}

type unitRunner func(context.Context, ...string) (string, error)

func systemctl(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "systemctl", args...).Output()
	if err != nil {
		return "", errors.New("systemd 操作失败，请核对服务状态和系统权限")
	}
	return strings.TrimSpace(string(b)), nil
}

func UnitStatus(ctx context.Context, panel bool) UnitState {
	if !SystemdAvailable() {
		return UnitState{State: "unavailable"}
	}
	name := "realmctl.service"
	if panel {
		name = panelService
	}
	return inspectUnit(ctx, unitDir, name, systemctl)
}

func inspectUnit(ctx context.Context, root, name string, run unitRunner) UnitState {
	result := UnitState{State: "unknown", Systemd: true}
	text, err := run(ctx, "show", name, "--no-pager", "--property=LoadState,UnitFileState,ActiveState,FragmentPath")
	if err != nil {
		return result
	}
	for _, line := range strings.Split(text, "\n") {
		field, value, _ := strings.Cut(line, "=")
		switch field {
		case "ActiveState":
			result.State = value
			result.Active = value == "active"
		case "LoadState":
			result.Installed = value != "not-found" && value != ""
		case "UnitFileState":
			result.Enabled = value == "enabled" || value == "enabled-runtime"
		case "FragmentPath":
			if value == filepath.Join(root, name) {
				if name == panelService {
					result.Managed = ownedUnit(value)
				} else {
					result.Managed = true
				}
			}
		}
	}
	return result
}

func ownedUnit(file string) bool {
	fi, err := os.Lstat(file)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0022 != 0 || fi.Size() > 16384 {
		return false
	}
	b, err := os.ReadFile(file)
	return err == nil && strings.HasPrefix(string(b), generated)
}

var systemChange sync.Mutex

// All unit names, verbs and ExecStart arguments are selected locally.
// In particular the web API cannot supply a program or a unit file.
func PanelAction(ctx context.Context, action, exe, dir string) error {
	if !SystemdAvailable() {
		return errors.New("常驻面板需要 Linux systemd。当前可用 realmctl panel 临时打开")
	}
	if os.Geteuid() != 0 {
		return errors.New("服务管理需要以 root 运行")
	}
	systemChange.Lock()
	defer systemChange.Unlock()
	return panelAction(ctx, unitDir, action, exe, dir, systemctl)
}

func panelAction(ctx context.Context, root, action, exe, dir string, run unitRunner) error {
	file := filepath.Join(root, panelService)
	info := inspectUnit(ctx, root, panelService, run)
	if info.Installed && !info.Managed {
		return errors.New("发现其他程序维护的同名面板服务，请先在本机检查，未修改")
	}
	if _, err := os.Lstat(file); !os.IsNotExist(err) && !ownedUnit(file) {
		return errors.New("已有面板服务文件不属于 realmctl，未覆盖")
	}
	switch action {
	case "install", "ensure":
		if !inspectUnit(ctx, root, "realmctl.service", run).Installed {
			return errors.New("请先运行 realmctl service install 安装核心服务")
		}
		raw, err := panelUnit(exe, dir)
		if err != nil {
			return err
		}
		if action == "ensure" && info.Managed {
			if previous, e := os.ReadFile(file); e == nil && string(previous) == raw {
				if !info.Enabled {
					if _, err = run(ctx, "enable", panelService); err != nil {
						return err
					}
				}
				if !info.Active {
					_, err = run(ctx, "start", panelService)
				}
				return err
			}
		}
		if e := store.WritePrivate(file, []byte(raw)); e != nil {
			return errors.New("无法写入面板服务文件")
		}
		if err = os.Chmod(file, 0644); err != nil {
			return errors.New("无法设置面板服务权限")
		}
		if _, err = run(ctx, "daemon-reload"); err != nil {
			return err
		}
		if _, err = run(ctx, "enable", panelService); err != nil {
			return err
		}
		verb := "start"
		if info.Active {
			verb = "restart"
		}
		_, err = run(ctx, verb, panelService)
		return err
	case "start", "stop", "restart", "enable", "disable", "uninstall":
		if !info.Managed {
			return errors.New("请先安装常驻面板服务")
		}
	default:
		return errors.New("不支持的面板服务操作")
	}
	if action == "uninstall" {
		if _, err := run(ctx, "disable", "--now", panelService); err != nil {
			return err
		}
		if !ownedUnit(file) {
			return errors.New("面板服务文件已改变，请重新核对")
		}
		if err := os.Remove(file); err != nil {
			return fmt.Errorf("无法移除面板服务文件：%w", err)
		}
		_, err := run(ctx, "daemon-reload")
		return err
	}
	_, err := run(ctx, action, panelService)
	return err
}

// EnsureService is for the installer opt-in. Never rewrite a custom unit or
// start a different instance just because it has the same name.
func EnsureService(ctx context.Context, exe, dir string, restart bool) error {
	if !SystemdAvailable() || os.Geteuid() != 0 {
		return errors.New("启用服务需要 Linux systemd 和 root 权限")
	}
	if _, err := panelUnit(exe, dir); err != nil {
		return err
	}
	state := UnitStatus(ctx, false)
	path := filepath.Join(unitDir, "realmctl.service")
	if state.State == "unknown" {
		return errors.New("无法读取核心服务状态")
	}
	if !state.Installed {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return errors.New("本机已有核心服务文件，请先核对现有安装")
		}
		return InstallService(exe, dir)
	}
	if !state.Managed {
		return errors.New("发现其他方式安装的核心服务，未更改。请核对实际程序目录")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 16384 || info.Mode().Perm()&0022 != 0 {
		return errors.New("请先检查已有服务单元的权限")
	}
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != Unit(exe, dir) {
		return errors.New("已有核心服务指向不同的程序或数据目录，或已被定制，未更改")
	}
	if _, err = systemctl(ctx, "enable", "realmctl.service"); err != nil {
		return err
	}
	if restart && state.Active {
		_, err = systemctl(ctx, "restart", "realmctl.service")
	} else {
		_, err = systemctl(ctx, "start", "realmctl.service")
	}
	return err
}
