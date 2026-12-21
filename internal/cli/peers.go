package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"realmctl/internal/peers"
)

func (a *app) peer(args []string) error {
	if len(args) == 0 {
		args = []string{"list"}
	}
	up, err := a.online()
	if err != nil {
		return err
	}
	if !up {
		return fmt.Errorf("请先启动 realmctl serve")
	}
	const base = "/api/peers"
	var out peers.Directory
	switch args[0] {
	case "list":
		err = a.call(http.MethodGet, base, nil, &out)
	case "name":
		switch len(args) {
		case 1:
			err = a.call(http.MethodGet, base, nil, &out)
		case 2:
			name := args[1]
			if name == "--reset" {
				name = ""
			} else if strings.TrimSpace(name) == "" {
				return fmt.Errorf("请填写本机名称，或使用 realmctl peer name --reset 恢复系统主机名")
			}
			err = a.call(http.MethodPut, base+"/name", map[string]string{"name": name}, &out)
		default:
			return fmt.Errorf("用法：realmctl peer name [名称|--reset]")
		}
	case "listen", "off":
		address := ""
		if args[0] == "listen" {
			if len(args) != 2 || strings.TrimSpace(args[1]) == "" {
				return fmt.Errorf("用法：realmctl peer listen 10.0.0.2:8688")
			}
			address = args[1]
		}
		err = a.call(http.MethodPut, base+"/listen", map[string]string{"listen": address}, &out)
	case "invite", "receive":
		flags := flag.NewFlagSet("peer invite", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		address := flags.String("address", "", "管理端用来连接本机的地址")
		manage := flags.Bool("manage", false, "允许管理转发")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return fmt.Errorf("用法：realmctl peer invite [--manage] [--address 10.0.0.2:8688]")
		}
		role := peers.Read
		if *manage {
			role = peers.Manage
		}
		var invite peers.Invitation
		path := base + "/invites"
		if args[0] == "receive" {
			if *manage {
				return fmt.Errorf("连入权限由被控端选择，请使用 peer receive [--address 地址]")
			}
			path = base + "/receive"
			role = "接收主动连入"
		}
		if err := a.call(http.MethodPost, path, map[string]string{"role": role, "address": *address}, &invite); err != nil {
			return err
		}
		if a.json {
			return printJSON(invite)
		}
		fmt.Fprintf(os.Stderr, "一次性配对码（%s），10 分钟内有效。仅交给要授权的管理端。\n", role)
		fmt.Println(invite.Code)
		return nil
	case "cancel":
		err = a.call(http.MethodDelete, base+"/invites", nil, &out)
	case "connect", "reverse":
		flags := flag.NewFlagSet("peer connect", flag.ContinueOnError)
		flags.SetOutput(io.Discard)
		name := flags.String("name", "", "本机显示的名称")
		ssh := flags.String("ssh", "", "清单中的 SSH 主机")
		manage := flags.Bool("manage", false, "允许对方管理本机")
		if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
			return fmt.Errorf("用法：realmctl peer connect [--name 名称] [--ssh 主机]，从标准输入读取配对码")
		}
		if fi, statErr := os.Stdin.Stat(); statErr == nil && fi.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprintln(os.Stderr, "请粘贴被控端生成的配对码并回车")
		}
		input := bufio.NewScanner(io.LimitReader(os.Stdin, 8194))
		if !input.Scan() {
			return fmt.Errorf("未读取到配对码")
		}
		if args[0] == "reverse" {
			if *ssh != "" {
				return fmt.Errorf("反向配对请使用管理端的接收码")
			}
			role := peers.Read
			if *manage {
				role = peers.Manage
			}
			if err := a.call(http.MethodPost, base+"/reverse", map[string]string{"code": strings.TrimSpace(input.Text()), "name": *name, "role": role}, &out); err != nil {
				return err
			}
			if a.json {
				return printJSON(out)
			}
			fmt.Println("已授权并主动连接管理端", role)
			return nil
		}
		if *manage {
			return fmt.Errorf("连接权限由发码端决定")
		}
		var server peers.ServerView
		if err := a.call(http.MethodPost, base+"/servers", map[string]string{"name": *name, "code": strings.TrimSpace(input.Text()), "ssh": *ssh}, &server); err != nil {
			return err
		}
		if a.json {
			return printJSON(server)
		}
		fmt.Printf("已连接 %s（%s），可在面板的服务器列表切换。\n", server.Name, server.Address)
		return nil
	case "revoke", "remove":
		if len(args) != 2 {
			return fmt.Errorf("用法：realmctl peer %s ID", args[0])
		}
		if err := a.call(http.MethodGet, base, nil, &out); err != nil {
			return err
		}
		path := "/controllers/"
		var ids []string
		if args[0] == "remove" {
			path = "/servers/"
			for _, server := range out.Servers {
				ids = append(ids, server.ID)
			}
		} else {
			for _, grant := range out.Controllers {
				ids = append(ids, grant.ID)
			}
		}
		var match string
		for _, id := range ids {
			if len(args[1]) >= 12 && strings.HasPrefix(id, args[1]) {
				if match != "" {
					return fmt.Errorf("ID 不唯一，请提供更多字符")
				}
				match = id
			}
		}
		if match == "" {
			return fmt.Errorf("找不到此 ID，请先执行 realmctl peer list")
		}
		out = peers.Directory{}
		err = a.call(http.MethodDelete, base+path+match, nil, &out)
	default:
		return fmt.Errorf("用法：realmctl peer list|name|listen|off|invite|receive|cancel|connect|reverse|revoke|remove")
	}
	if err != nil {
		return err
	}
	if args[0] == "name" {
		if a.json {
			return printJSON(map[string]string{"local_name": out.LocalName, "hostname": out.Hostname})
		}
		fmt.Println(peers.LocalLabel(out.LocalName))
		return nil
	}
	if a.json {
		return printJSON(out)
	}
	if out.LocalName != "" {
		fmt.Printf("本机 %s（%s）\n", out.LocalName, out.Hostname)
	}
	if out.Running {
		fmt.Println("远程管理监听", out.Listen)
	} else if out.Error != "" {
		fmt.Println("远程管理未启动", out.Error)
	} else {
		fmt.Println("本机未开放入站管理")
	}
	fmt.Println("我管理的服务器")
	for _, s := range out.Servers {
		address := s.Address
		if s.SSH != "" {
			address = sshModeLabel(s.SSHMode) + " " + s.SSH + " → " + address
		}
		if s.Group != "" {
			address += " · " + s.Group
		}
		fmt.Printf("  %.12s  %s  %s  %s\n", s.ID, s.Name, address, s.Role)
	}
	fmt.Println("已授权的管理端")
	for _, c := range out.Controllers {
		mode := ""
		if c.Reverse {
			mode = " · 主动连出"
		}
		fmt.Printf("  %.12s  %s  %s%s\n", c.ID, c.Name, c.Role, mode)
	}
	return nil
}

func sshModeLabel(mode string) string {
	switch mode {
	case "session":
		return "SSH 专用会话"
	case "forward":
		return "SSH 隧道"
	default:
		return "SSH"
	}
}
