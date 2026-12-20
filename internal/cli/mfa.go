package cli

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"realmctl/internal/panel"
)

func (a *app) mfa(args []string) error {
	if len(args) == 0 {
		args = []string{"status"}
	}
	if len(args) > 2 {
		return errors.New("用法：realmctl mfa status|enable|disable [owner|账号 ID]")
	}
	st, err := a.read()
	if err != nil {
		return err
	}
	names := map[string]string{"owner": "本机所有者"}
	for _, op := range st.Operators {
		names[op.ID] = op.Name
	}
	id := "owner"
	if len(args) > 1 {
		id = args[1]
	}
	switch args[0] {
	case "status":
		var rows []map[string]any
		for key, name := range names {
			if len(args) > 1 && key != id {
				continue
			}
			on, err := panel.HasFactor(a.dataDir, key)
			if err != nil {
				return err
			}
			rows = append(rows, map[string]any{"id": key, "name": name, "enabled": on})
			if !a.json {
				fmt.Printf("%s  %s  %s\n", key, name, map[bool]string{true: "已启用", false: "未启用"}[on])
			}
		}
		if len(rows) == 0 {
			return errors.New("账号不存在")
		}
		if a.json {
			return printJSON(rows)
		}
		return nil
	case "enable":
		if names[id] == "" {
			return errors.New("请用 realmctl mfa status 查询本机账号 ID")
		}
		if on, e := panel.HasFactor(a.dataDir, id); e != nil {
			return e
		} else if on {
			return errors.New("此账号已配置动态验证码")
		}
		info, e := os.Stdout.Stat()
		if e != nil || info.Mode()&os.ModeCharDevice == 0 || a.json {
			return errors.New("绑定动态验证码请在本机可信终端交互执行")
		}
		key, e := panel.NewFactor()
		if e != nil {
			return e
		}
		fmt.Printf("在验证器中为 %s 添加 TOTP（6 位，30 秒，SHA-1），此密钥仅显示一次。请勿转发或写入日志。\n%s\n输入当前 6 位验证码并回车  ", names[id], key)
		line, e := bufio.NewReader(os.Stdin).ReadString('\n')
		if e != nil {
			return errors.New("绑定未完成")
		}
		if err = panel.SetFactor(a.dataDir, id, key, strings.TrimSpace(line)); err != nil {
			return err
		}
		fmt.Println("已启用面板动态验证码。请等下一枚验证码再登录。")
		return nil
	case "disable":
		if on, e := panel.HasFactor(a.dataDir, id); e != nil {
			return e
		} else if !on {
			return errors.New("此账号未启用动态验证码")
		}
		if err = panel.SetFactor(a.dataDir, id, "", ""); err != nil {
			return err
		}
		fmt.Println("已停用该账号的面板动态验证码")
		return nil
	}
	return errors.New("用法：realmctl mfa status|enable|disable [owner|账号 ID]")
}
