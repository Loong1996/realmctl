package cli

import (
	"errors"
	"fmt"
	"net/http"

	"realmctl/internal/engine"
	"realmctl/internal/ops"
)

func (a *app) reload(args []string) error {
	if len(args) > 1 {
		return errors.New("用法：realmctl reload [auto|ports|single]")
	}
	if len(args) > 0 {
		if err := a.saveSettings(ops.SettingsIn{ReloadMode: &args[0]}); err != nil {
			return err
		}
	}
	st, err := a.read()
	if err != nil {
		return err
	}
	var out struct {
		Config   string         `json:"reload_mode"`
		Active   *engine.Reload `json:"reload,omitempty"`
		Error    string         `json:"realm_error,omitempty"`
		Firewall string         `json:"firewall_error,omitempty"`
	}
	out.Config = st.Settings.ReloadMode
	if len(args) > 0 && args[0] != out.Config {
		return errors.New("守护进程未保存更新方式，请确认正在运行的版本")
	}
	up, err := a.online()
	if err != nil {
		return err
	}
	if up {
		if err = a.call(http.MethodGet, "/api/overview", nil, &out); err != nil {
			return err
		}
		if out.Active == nil {
			return errors.New("当前服务版本未提供规则更新状态")
		}
	}
	if a.json {
		if err = printJSON(out); err != nil {
			return err
		}
	} else {
		fmt.Println("配置", out.Config)
		if r := out.Active; r != nil {
			fmt.Printf("运行 %s · %d 个进程 · 上次同步保留 %d，启动 %d，停止 %d\n", r.Mode, r.Workers, r.Kept, r.Started, r.Stopped)
		}
	}
	if out.Error != "" || out.Firewall != "" {
		return fmt.Errorf("转发未完全生效。%s %s", out.Error, out.Firewall)
	}
	return nil
}
