package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
	"realmctl/internal/sshlink"
)

// Never accept a password as an argument or environment variable. A pipe
// is supported for automation and reads exactly one bounded UTF-8 line.
func readSecret(prompt string, stdin bool) (string, error) {
	var raw []byte
	var err error
	if stdin {
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, 1027))
		raw = []byte(strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r"))
	} else {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return "", errors.New("请在可信终端交互输入，或用 --password-stdin 从管道读取")
		}
		fmt.Fprint(os.Stderr, prompt+"  ")
		raw, err = term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
	}
	defer clear(raw)
	if err != nil || len(raw) == 0 || len(raw) > 1024 || !utf8.Valid(raw) || strings.ContainsAny(string(raw), "\n\r\x00") {
		return "", errors.New("凭据须为一行有效文本，不能超过 1024 字节")
	}
	return string(raw), nil
}

func (a *app) listSSH(details bool) error {
	v, err := sshlink.Routes(a.dataDir)
	if err != nil {
		return err
	}
	if a.json {
		if details {
			return printJSON(v)
		}
		return printJSON(v.Hosts)
	}
	for _, name := range v.Hosts {
		if p, ok := v.Profiles[name]; ok {
			fmt.Printf("%s  %s  %s", p.Name, p.Endpoint(), map[string]string{"system": "系统 OpenSSH", "key": "私钥", "password": "密码"}[p.Auth])
			if p.Via != "" {
				fmt.Printf("  经 %s", p.Via)
			}
			if details && p.Fingerprint != "" {
				fmt.Printf("  %s", p.Fingerprint)
			}
			fmt.Println()
		} else {
			fmt.Println(name)
		}
	}
	return nil
}

func (a *app) sshProfiles(action string, args []string) error {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var name, alias, via, pin, keyFile, host, user string
	var port int
	var batch, password, stdin, protected, replace, details, system bool
	switch action {
	case "allow":
		fs.StringVar(&name, "name", "", "SSH 别名")
		fs.StringVar(&alias, "alias", "", "SSH 别名")
		fs.StringVar(&host, "host", "", "SSH 地址")
		fs.StringVar(&user, "user", "", "SSH 登录账号")
		fs.IntVar(&port, "port", 22, "SSH 端口")
		fs.StringVar(&via, "via", "", "跳板别名")
		fs.StringVar(&pin, "fingerprint", "", "已核对的 SHA256 指纹")
		fs.StringVar(&keyFile, "identity-file", "", "导入本机私钥文件")
		fs.BoolVar(&protected, "passphrase", false, "交互输入私钥口令")
		fs.BoolVar(&password, "password", false, "交互输入 SSH 密码")
		fs.BoolVar(&stdin, "password-stdin", false, "从标准输入读取密码")
		fs.BoolVar(&system, "system", false, "明确改用系统 OpenSSH")
		fs.BoolVar(&replace, "replace", false, "更新已登记的别名")
		fs.BoolVar(&batch, "batch", false, "把所有参数按独立的系统 SSH 目标处理")
	case "fingerprint":
		fs.StringVar(&via, "via", "", "跳板别名")
	case "list":
		fs.BoolVar(&details, "details", false, "显示主机资料和指纹")
	}
	// Accept options before or after the positional alias and endpoint.
	var options, hosts []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			hosts = append(hosts, arg)
			continue
		}
		options = append(options, arg)
		switch arg {
		case "--alias", "--host", "--user", "--port", "-alias", "-host", "-user", "-port", "--name", "--via", "--fingerprint", "--identity-file", "-name", "-via", "-fingerprint", "-identity-file":
			if i+1 < len(args) {
				i++
				options = append(options, args[i])
			}
		}
	}
	if fs.Parse(options) != nil || fs.NArg() != 0 {
		return errors.New("请检查 SSH 参数，密码不能放在命令行中")
	}
	if action == "allow" {
		given := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
		if given["name"] && given["alias"] || given["name"] && name == "" || given["alias"] && alias == "" {
			return errors.New("请只指定一个非空的 SSH 别名")
		}
		if alias != "" {
			name = alias
		}
		if given["host"] || given["port"] || given["user"] {
			if batch || host == "" || strings.ContainsAny(host, "@=/") || port < 1 || port > 65535 || given["user"] && (user == "" || strings.Contains(user, "@")) {
				return errors.New("使用独立字段时请填写 --host 主机 [--user 账号] [--port 端口]")
			}
			if name == "" && len(hosts) == 1 {
				name, hosts = hosts[0], nil
			}
			if name == "" || len(hosts) > 0 || name == "-" {
				return errors.New("分开填写主机时请提供一个别名，无需重复写 SSH 地址")
			}
			if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
				host = host[1 : len(host)-1]
			}
			if strings.Contains(host, ":") && net.ParseIP(host) == nil {
				return errors.New("--host 请只填写主机地址，使用 --port 指定端口")
			}
			address := net.JoinHostPort(host, strconv.Itoa(port))
			if user != "" {
				address = user + "@" + address
			}
			hosts = []string{address}
		}
	}
	if action == "list" {
		if len(hosts) != 0 {
			return errors.New("用法：realmctl ssh list [--details]")
		}
		return a.listSSH(details)
	}
	if action == "test" {
		if len(hosts) != 1 {
			return errors.New("用法：realmctl ssh test 主机别名")
		}
		if err := sshlink.TestLogin(context.Background(), a.dataDir, hosts[0]); err != nil {
			return err
		}
		if a.json {
			return printJSON(map[string]bool{"ok": true})
		}
		fmt.Println("SSH 登录成功")
		return nil
	}
	if action == "fingerprint" {
		if len(hosts) != 1 {
			return errors.New("用法：realmctl ssh fingerprint [--via 跳板] 用户@主机:端口")
		}
		p, err := sshlink.ParseProfile("probe", hosts[0])
		if err != nil {
			return err
		}
		info, err := sshlink.Fingerprint(context.Background(), a.dataDir, p.Host, p.Port, via)
		if err != nil {
			return err
		}
		if a.json {
			return printJSON(info)
		}
		fmt.Printf("%s  %s  %s\n", p.Addr(), info.Algorithm, info.Fingerprint)
		return nil
	}
	if len(hosts) == 1 && hosts[0] == "-" {
		if stdin {
			return errors.New("主机列表和密码不能同时从标准输入读取")
		}
		batch = true
		hosts = nil
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			line, _, _ := strings.Cut(sc.Text(), "#")
			hosts = append(hosts, strings.Fields(line)...)
		}
		if err := sc.Err(); err != nil {
			return err
		}
	}
	if action == "allow" && !batch && name == "" {
		switch {
		case len(hosts) == 1 && strings.Contains(hosts[0], "="):
			name, hosts[0], _ = strings.Cut(hosts[0], "=")
			if name == "" {
				return errors.New("别名不能为空")
			}
		case len(hosts) == 2 && !strings.ContainsAny(hosts[0], "@:[]") && net.ParseIP(hosts[0]) == nil && (strings.ContainsAny(hosts[1], "@:") || utf8.RuneCountInString(hosts[0]) != len(hosts[0])):
			name, hosts = hosts[0], hosts[1:]
		}
	}
	if name == "" || action == "remove" {
		if system || password || stdin || protected || keyFile != "" || via != "" || pin != "" || replace {
			return errors.New("使用凭据请指定 --name 别名 和 用户@主机:端口")
		}
		if err := sshlink.UpdateInventory(a.dataDir, hosts, action == "remove"); err != nil {
			return err
		}
		return a.listSSH(false)
	}
	if batch || len(hosts) != 1 || system && (password || stdin || keyFile != "") || password && stdin || (password || stdin) && keyFile != "" || protected && keyFile == "" {
		return errors.New("用法：realmctl ssh allow [--name] 别名 用户@主机:端口 [--password | --identity-file 文件] [--via 跳板]")
	}
	p, err := sshlink.ParseProfile(name, hosts[0])
	if err != nil {
		return err
	}
	view, err := sshlink.Routes(a.dataDir)
	if err != nil {
		return err
	}
	p.Via = via
	if old, ok := view.Profiles[name]; ok && replace {
		if via == "" {
			p.Via = old.Via
		}
		if old.Auth != sshlink.ProfileSystem && !system && !password && !stdin && keyFile == "" {
			return errors.New("已有主机保存了凭据。请指定 --password、--password-stdin 或 --identity-file，或用 --system 明确切换到系统 OpenSSH")
		}
	}
	if password || stdin {
		p.Auth = sshlink.ProfilePassword
	}
	if keyFile != "" {
		p.Auth = sshlink.ProfileKey
	}
	var c sshlink.Credential
	if p.Auth != sshlink.ProfileSystem {
		if p.User == "" {
			return errors.New("请使用 用户@主机:端口 指定登录账号")
		}
		if pin == "" {
			if stdin || a.json || !term.IsTerminal(int(os.Stdin.Fd())) {
				return errors.New("请先核对 ssh fingerprint 的结果，用 --fingerprint SHA256:… 指定可信指纹")
			}
			info, e := sshlink.Fingerprint(sshlink.PinInventory(context.Background(), view.Revision), a.dataDir, p.Host, p.Port, p.Via)
			if e != nil {
				return e
			}
			fmt.Fprintf(os.Stderr, "%s  %s  %s\n请从目标机控制台核对指纹，确认一致后输入 yes  ", p.Addr(), info.Algorithm, info.Fingerprint)
			line, e := bufio.NewReader(os.Stdin).ReadString('\n')
			if e != nil || strings.TrimSpace(line) != "yes" {
				return errors.New("未确认主机身份，未保存")
			}
			pin = info.Fingerprint
		}
		p.Fingerprint = pin
		if keyFile != "" {
			fi, e := os.Lstat(keyFile)
			if e != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0077 != 0 || fi.Size() > 24<<10 {
				return errors.New("请指定仅当前用户可读取的普通私钥文件，最大 24 KiB")
			}
			b, e := os.ReadFile(keyFile)
			if e != nil {
				return errors.New("无法读取私钥")
			}
			c.PrivateKey = string(b)
			clear(b)
			if protected {
				c.Passphrase, err = readSecret("私钥口令", false)
			}
		} else {
			c.Password, err = readSecret("SSH 密码", stdin)
		}
		if err != nil {
			return err
		}
	} else if pin != "" {
		return errors.New("系统 OpenSSH 主机由 known_hosts 核验，指定指纹时请同时选择密码或私钥")
	}
	if err = sshlink.SaveProfile(a.dataDir, p, c, view.Revision, replace); err != nil {
		return err
	}
	return a.listSSH(false)
}
