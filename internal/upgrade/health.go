package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/meter"
	"realmctl/internal/model"
)

const managedRoot = "/opt/realmctl"

type overview struct {
	Reload struct {
		Failed []int `json:"failed_ports"`
	} `json:"reload"`
	Version       string `json:"version"`
	DataDir       string `json:"data_dir"`
	Sync          string `json:"last_sync"`
	RealmError    string `json:"realm_error"`
	FirewallError string `json:"firewall_error"`
	Running       bool   `json:"realm_running"`
	Ports         *int   `json:"port_count"`
	Live          struct {
		Rules map[string]struct {
			Listen string `json:"listen"`
		} `json:"rules"`
	} `json:"live"`
}

func (o overview) checkAt(version, dataDir string, rules []model.Rule, legacy bool) error {
	if o.Version != version || o.DataDir != dataDir || o.Sync == "" || o.Ports == nil {
		return errors.New("未能确认版本、数据目录或首次同步")
	}
	if o.FirewallError != "" {
		return errors.New("防火墙同步失败")
	}
	if len(o.Reload.Failed) > 0 {
		return fmt.Errorf("转发端口 %v 未能启动", o.Reload.Failed[:min(8, len(o.Reload.Failed))])
	}
	if o.RealmError != "" || *o.Ports > 0 && !o.Running {
		return errors.New("转发程序未正常运行")
	}
	n := 0
	for _, r := range rules {
		if !r.Enabled {
			continue
		}
		// v0.1.x reported aggregate port health, before per-rule live data.
		if legacy && strings.HasPrefix(version, "v0.1.") && o.Live.Rules == nil {
			n++
			continue
		}
		switch o.Live.Rules[r.ID].Listen {
		case "paused":
			continue
		case "ready":
			n++
		default:
			return errors.New("存在未就绪的转发端口")
		}
	}
	if n != *o.Ports {
		return errors.New("监听端口数不一致")
	}
	return nil
}

func command(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return "", errors.New("目标机命令未完成")
	}
	return strings.TrimSpace(string(out)), nil
}

func programVersion(ctx context.Context, path string) (string, error) {
	return command(ctx, path, "version")
}

func property(ctx context.Context, key string) string {
	value, _ := command(ctx, "systemctl", "show", "-p", key, "--value", "realmctl.service")
	return value
}

func localRead(ctx context.Context, path, token string, dst any) error {
	// Never follow redirects or use the global HTTP proxy for owner requests.
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+model.ControlListen+"/api/"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("管理接口未就绪")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(dst)
}

type serviceLocation struct {
	root, data string
	legacy     bool
}

var originalLocation = serviceLocation{root: managedRoot, data: managedRoot + "/data"}

func (l serviceLocation) checkService(ctx context.Context, version string) (int, error) {
	if property(ctx, "ActiveState") != "active" {
		return 0, errors.New("systemd 服务未就绪")
	}
	pid := property(ctx, "MainPID")
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 1 {
		return 0, errors.New("无法确认服务进程")
	}
	running, err := os.Stat("/proc/" + pid + "/exe")
	installed, e := os.Stat(filepath.Join(l.root, "realmctl"))
	if err != nil || e != nil || !os.SameFile(running, installed) {
		return 0, errors.New("服务进程与已安装的程序不符")
	}
	sockets, ok := meter.ProcessSockets(n)
	if !ok || !sockets[8687].TCP {
		return 0, errors.New("本机管理端口不属于在用服务")
	}
	var state struct {
		Settings struct {
			Token      string `json:"token"`
			PeerListen string `json:"peer_listen"`
		} `json:"settings"`
		Rules []model.Rule `json:"rules"`
	}
	raw, err := regular(filepath.Join(l.data, "state.json"), 64<<20)
	if err != nil || json.Unmarshal(raw, &state) != nil || state.Settings.Token == "" {
		return 0, errors.New("无法检查本机配置")
	}
	var o overview
	if localRead(ctx, "overview", state.Settings.Token, &o) != nil {
		return 0, errors.New("本机管理接口不可用")
	}
	if err = o.checkAt(version, l.data, state.Rules, l.legacy); err != nil {
		return 0, err
	}
	if state.Settings.PeerListen != "" {
		var peer struct {
			Running bool   `json:"running"`
			Listen  string `json:"listen"`
		}
		if localRead(ctx, "peers", state.Settings.Token, &peer) != nil || !peer.Running || peer.Listen != state.Settings.PeerListen {
			return 0, errors.New("远程管理监听未恢复")
		}
	}
	return n, nil
}

func (l serviceLocation) healthy(ctx context.Context, version string) error {
	_, err := l.checkService(ctx, version)
	return err
}

func (l serviceLocation) restart(ctx context.Context, version string) error {
	// A failed candidate can have tripped StartLimitBurst. Clear only this
	// service's counter so that the original executable can be started.
	_, _ = command(ctx, "systemctl", "reset-failed", "realmctl.service")
	change, cancel := context.WithTimeout(ctx, 25*time.Second)
	err := exec.CommandContext(change, "systemctl", "restart", "realmctl.service").Run()
	cancel()
	if err != nil {
		return errors.New("systemd 重启失败")
	}
	wait, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	return waitStable(wait, time.Second, 3*time.Second, func() (int, error) { return l.checkService(wait, version) })
}

// Allow a full meter sample between healthy observations. A probe canceled
// in the middle of systemctl must not mask the last completed diagnosis.
func waitStable(ctx context.Context, interval, stable time.Duration, probe func() (int, error)) error {
	var pid int
	var since time.Time
	unstable := errors.New("服务未能保持稳定运行")
	last := unstable
	for ctx.Err() == nil {
		current, err := probe()
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			pid, last = 0, err
		} else if current != pid {
			pid, since, last = current, time.Now(), unstable
		} else if time.Since(since) >= stable {
			return nil
		}
		select {
		case <-ctx.Done():
			return last
		case <-time.After(interval):
		}
	}
	return last
}
