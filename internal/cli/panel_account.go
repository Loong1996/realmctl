package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"golang.org/x/term"
	"realmctl/internal/console"
)

func (a *app) ownerAccount(args []string) error {
	const usage = "用法：realmctl panel account status|set 账号 [--password-stdin]|disable"
	current, err := console.Account(a.dataDir)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		args = []string{"status"}
	}
	switch args[0] {
	case "status":
		if len(args) != 1 {
			return errors.New(usage)
		}
		if a.json {
			return printJSON(current)
		}
		if current.Enabled {
			fmt.Println("面板管理员", current.Username)
		} else {
			fmt.Println("未设置固定管理员，使用本次面板口令")
		}
		return nil
	case "disable":
		if len(args) != 1 {
			return errors.New(usage)
		}
		_, err = console.ChangeOwner(a.dataDir, "", "", current.Revision, true)
		if err == nil {
			fmt.Println("固定账号与旧会话已失效。请重启面板生成新的临时口令。")
		}
		return err
	case "set":
		stdin := slices.Contains(args[1:], "--password-stdin")
		if stdin {
			args = slices.DeleteFunc(slices.Clone(args), func(s string) bool { return s == "--password-stdin" })
		}
		if len(args) != 2 {
			return errors.New(usage)
		}
		password, err := readSecret("面板密码（至少 12 个字符）", stdin)
		if err != nil {
			return err
		}
		if !stdin {
			again, e := readSecret("再次输入", false)
			if e != nil || password != again {
				return errors.New("两次输入的密码不一致")
			}
		}
		result, err := console.ChangeOwner(a.dataDir, args[1], password, current.Revision, false)
		if err != nil {
			return err
		}
		if a.json {
			return printJSON(result)
		}
		fmt.Println("已保存面板管理员账号。旧口令和会话失效，请重新登录。")
		return nil
	default:
		return errors.New(usage)
	}
}

func (a *app) panelPassword() error {
	if a.json || !term.IsTerminal(int(os.Stdout.Fd())) {
		return errors.New("请在本机可信终端查看临时口令")
	}
	v, err := console.Account(a.dataDir)
	if err != nil {
		return err
	}
	if v.Enabled {
		return errors.New("已设置固定管理员。如需重置，请运行 realmctl panel account set 账号")
	}
	fi, e := os.Lstat(console.LoginFile)
	if e != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() != 33 {
		return errors.New("没有可用的常驻面板临时口令，请核对面板状态")
	}
	b, e := os.ReadFile(console.LoginFile)
	if e != nil || len(b) != 33 {
		return errors.New("请使用面板服务账号查看临时口令")
	}
	defer clear(b)
	fmt.Printf("面板临时口令 %s", b)
	return nil
}
