// Package sshlink implements the SSH operations available to the server
// owner: a pinned peer connection, and a fixed installation and update
// workflow. No panel or peer may select an arbitrary remote command or SSH flag.
package sshlink

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const inventory = "ssh_hosts"

var (
	userName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$`)
	hostName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,252}$`)
)

func arguments(target string) ([]string, error) {
	invalid := errors.New("SSH 主机格式应为别名或 [用户@]主机[:端口]，IPv6 地址请加方括号")
	args := []string{"-T", "-oBatchMode=yes", "-oStrictHostKeyChecking=yes", "-oUpdateHostKeys=no",
		"-oPasswordAuthentication=no", "-oKbdInteractiveAuthentication=no", "-oForwardAgent=no",
		"-oClearAllForwardings=yes", "-oPermitLocalCommand=no", "-oControlMaster=no", "-oControlPath=none",
		"-oForwardX11=no", "-oConnectTimeout=8", "-oServerAliveInterval=15", "-oServerAliveCountMax=2",
		"-oLogLevel=ERROR"}
	host := target
	if user, h, ok := strings.Cut(target, "@"); ok {
		if !userName.MatchString(user) {
			return nil, invalid
		}
		args = append(args, "-l", user)
		host = h
	}
	if strings.Contains(host, ":") {
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
			if net.ParseIP(host) == nil {
				return nil, invalid
			}
		} else {
			h, port, err := net.SplitHostPort(host)
			n, e := strconv.Atoi(port)
			if err != nil || e != nil || strconv.Itoa(n) != port || n < 1 || n > 65535 {
				return nil, invalid
			}
			args = append(args, "-p", port)
			host = h
		}
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsUnspecified() || ip.IsMulticast() {
			return nil, invalid
		}
	} else if !hostName.MatchString(host) {
		return nil, invalid
	}
	return append(args, host), nil
}

// Legacy entries are system OpenSSH hosts authorized in ssh_hosts.
func legacyInventory(dir string) ([]string, error) {
	p := filepath.Join(dir, inventory)
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Size() > 1<<20 {
		return nil, errors.New("SSH 清单必须为不可由组或其他用户写入的普通文件，最大 1 MiB")
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		target, _, _ := strings.Cut(line, "#")
		target = strings.TrimSpace(target)
		if target == "" {
			continue
		}
		if _, err := arguments(target); err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	sort.Strings(out)
	return out, nil
}

func Inventory(dir string) ([]string, error) {
	v, err := Routes(dir)
	return v.Hosts, err
}

func UpdateInventory(dir string, hosts []string, remove bool) error {
	return UpdateInventoryAt(dir, hosts, remove, "")
}

func UpdateInventoryAt(dir string, hosts []string, remove bool, revision string) error {
	if len(hosts) == 0 {
		return errors.New("请指定至少一台 SSH 主机")
	}
	lock, err := inventoryLock(dir)
	if err != nil {
		return err
	}
	defer lock.Close()
	v, err := Routes(dir)
	if err != nil {
		return err
	}
	if revision != "" && revision != v.Revision {
		return ErrChanged
	}
	prev, err := legacyInventory(dir)
	if err != nil {
		return err
	}
	managed := false
	for _, host := range hosts {
		if _, err := arguments(host); err != nil {
			return err
		}
		if _, ok := v.profiles[host]; ok {
			if !remove {
				return ErrDuplicate
			}
			managed = true
		}
	}
	if managed {
		for _, host := range hosts {
			if !remove || v.profiles[host].Name == "" {
				return errors.New("请将托管主机与系统 SSH 清单分开移除")
			}
			delete(v.profiles, host)
		}
		return saveProfiles(dir, v.profiles)
	}
	set := map[string]bool{}
	for _, target := range prev {
		set[target] = true
	}
	for _, target := range hosts {
		if _, err := arguments(target); err != nil {
			return err
		}
		if remove {
			delete(set, target)
		} else {
			set[target] = true
		}
	}
	lines := make([]string, 0, len(set))
	for name := range set {
		lines = append(lines, name)
	}
	sort.Strings(lines)
	raw := strings.Join(lines, "\n") + "\n"
	if len(raw) > 1<<20 {
		return errors.New("SSH 清单过大")
	}
	f, err := os.CreateTemp(dir, ".ssh-hosts-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(raw)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, inventory))
}

func Allowed(dir, target string) error {
	_, err := Route(dir, target)
	return err
}

func managementPort(forward string) bool {
	host, port, err := net.SplitHostPort(forward)
	n, e := strconv.Atoi(port)
	return err == nil && e == nil && n > 0 && n <= 65535 && n != 8687 && n != 22 && (host == "127.0.0.1" || host == "::1")
}

func (v InventoryView) systemCommand(ctx context.Context, dir, target, forward, script string, viaTunnel bool) (*exec.Cmd, error) {
	via, err := v.route(dir, target)
	if err != nil {
		return nil, err
	}
	if v.profiles[target].native() {
		return nil, errRoute
	}
	args, err := arguments(v.endpoint(target))
	if err != nil {
		return nil, err
	}
	if forward != "" {
		if !viaTunnel && !managementPort(forward) {
			return nil, errors.New("SSH 隧道只能连接对端回环地址上的 realmctl 管理端口")
		}
		dest := args[len(args)-1]
		args = append(args[:len(args)-1], "-W", forward, dest)
	} else if script != "" {
		args = append(args, script)
	} else {
		return nil, errors.New("缺少 SSH 操作")
	}
	if via != "" {
		// Keep the filename constant even when the data path contains spaces.
		args = append([]string{"-F", jumpConfigName, "-J", v.endpoint(via)}, args...)
	}
	cmd := exec.CommandContext(ctx, "ssh", args...)
	if via != "" {
		cmd.Dir = dir
	}
	cmd.WaitDelay = 3 * time.Second
	return cmd, nil
}

type tunnel struct {
	net.Conn
	cmd     *exec.Cmd
	once    sync.Once
	failure chan error
}

func (t *tunnel) Close() error {
	err := t.Conn.Close()
	t.once.Do(func() { _ = t.cmd.Process.Kill() })
	return err
}

// Dial uses ssh -W rather than reserving a local TCP port. TLS still pins the
// remote identity and authenticates every operation inside the SSH channel.
func Dial(ctx context.Context, dir, target, forward string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !managementPort(forward) {
		return nil, errors.New("SSH 隧道只能连接对端回环地址上的 realmctl 管理端口")
	}
	v, err := Routes(dir)
	if err != nil {
		return nil, err
	}
	if err = checkRevision(ctx, v); err != nil {
		return nil, err
	}
	if v.profiles[target].native() {
		return v.dialManaged(ctx, dir, target, forward)
	}
	return v.systemPipe(dir, target, forward, false)
}

func (v InventoryView) systemPipe(dir, target, forward string, viaTunnel bool) (net.Conn, error) {
	cmd, err := v.systemCommand(context.Background(), dir, target, forward, "", viaTunnel)
	if err != nil {
		return nil, err
	}
	return commandPipe(cmd, !viaTunnel)
}

func commandPipe(cmd *exec.Cmd, classify bool) (net.Conn, error) {
	var diagnostic capped
	if classify {
		cmd.Stderr = &diagnostic
	}
	local, remote := net.Pipe()
	cmd.Stdin = remote
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		local.Close()
		remote.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		local.Close()
		remote.Close()
		return nil, err
	}
	t := &tunnel{Conn: local, cmd: cmd}
	if classify {
		t.failure = make(chan error, 1)
	}
	go func() {
		n, _ := io.Copy(remote, stdout)
		_ = remote.Close()
		err := cmd.Wait()
		if classify {
			if err != nil && n == 0 {
				t.failure <- openSSHFailure(diagnostic.buf.String())
			}
			close(t.failure)
		}
	}()
	return t, nil
}

// OpenSSH reports a refused -W on stderr only after the subprocess
// exits. Never let a failed TLS exchange trigger a second connection.
func ForwardFailure(c net.Conn, err error) error {
	t, ok := c.(*tunnel)
	if !ok || t.failure == nil || !(errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || errors.Is(err, io.ErrUnexpectedEOF)) {
		return err
	}
	select {
	case classified := <-t.failure:
		if classified != nil {
			return classified
		}
	case <-time.After(time.Second):
	}
	return err
}

func openSSHFailure(text string) error {
	switch {
	case strings.Contains(text, "Host key verification failed"), strings.Contains(text, "REMOTE HOST IDENTIFICATION HAS CHANGED"):
		return errHostKey
	case strings.Contains(text, "Permission denied"):
		return errAuth
	case strings.Contains(text, "connect failed:"), strings.Contains(text, "Connection closed by UNKNOWN"), strings.Contains(text, "Connection closed by remote host"):
		return errConnect
	case strings.Contains(text, "stdio forwarding failed"):
		return ErrForwardDenied
	}
	return nil
}

// Never send remote stderr, installation output or one-time codes to a log.
type capped struct{ buf bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	n := len(p)
	if left := (64 << 10) - c.buf.Len(); left > 0 {
		_, _ = c.buf.Write(p[:min(n, left)])
	}
	return n, nil
}

// rejected marks a failure before a remote upgrade worker was started.
type rejected struct{ error }

func run(ctx context.Context, dir, host, script string, in io.Reader) ([]byte, error) {
	v, err := Routes(dir)
	if err != nil {
		return nil, err
	}
	if err = checkRevision(ctx, v); err != nil {
		return nil, err
	}
	var out, diagnostic capped
	var status int
	if v.profiles[host].native() {
		status, err = v.executeManaged(ctx, dir, host, script, in, &out, &diagnostic)
		if err != nil && status == 0 {
			return nil, err
		}
	} else {
		cmd, e := v.systemCommand(ctx, dir, host, "", script, false)
		if e != nil {
			return nil, e
		}
		cmd.Stdout = &out
		cmd.Stderr = &diagnostic
		cmd.Stdin = in
		err = cmd.Run()
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			status = exit.ExitCode()
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.New("SSH 操作超时或已取消，请核对目标机状态")
		}
		msg := diagnostic.buf.String()
		switch {
		case strings.Contains(msg, "Host key verification failed"), strings.Contains(msg, "HOST IDENTIFICATION HAS CHANGED"):
			return nil, errors.New("SSH 主机身份未确认或已变化，请核实后更新管理端 known_hosts")
		case strings.Contains(msg, "Permission denied"), strings.Contains(msg, "authentication methods"):
			return nil, errors.New("SSH 登录失败，请检查服务用户的密钥和远端授权")
		case strings.Contains(msg, "sudo:"):
			return nil, errors.New("安装需要 root 或已配置的免交互 sudo 权限")
		}
		if status != 0 {
			switch status {
			case 53:
				return nil, &rejected{errors.New("传送的升级程序不可运行，请核对目标架构和管理端离线包")}
			case 49:
				return nil, &rejected{errors.New("仅支持具有 systemd-run 和 flock 的 SSH 托管安装，请检查服务目录和权限")}
			case 50:
				return nil, &rejected{errors.New("目标机已有上传任务，请稍后重试")}
			case 51:
				return nil, &rejected{errors.New("无法启动目标机的临时升级服务，原程序未替换")}
			case 40:
				return nil, errors.New("目标机需要 Linux、systemd、tar 和 sha256sum")
			case 41:
				return nil, ErrExisting
			case 54:
				return nil, errAdopted
			case 55:
				return nil, &rejected{errors.New("接管需要 systemd-run、flock、tar、sha256sum、stat 和 mktemp")}
			case 56:
				return nil, &rejected{errors.New("请检查目标机 /var/lib 的目录权限和可用空间")}
			case 58:
				return nil, &rejected{errors.New("目标机 /var/lib 可用空间不足，请预留升级包和 64 MiB")}
			case 57:
				return nil, &rejected{errors.New("目标机运行的程序已变化，未配对")}
			case 42:
				return nil, &rejected{errors.New("安装包校验失败，未启用服务")}
			case 43:
				return nil, errors.New("服务启动失败，已保留安装文件，请检查目标机的 systemd 日志")
			case 44:
				return nil, errors.New("已有管理监听地址不在回环接口，未更改。请核对并使用配对码")
			case 48:
				return nil, errors.New("未能补齐依赖，请检查目标机系统软件源、网络和 realmctl 版本")
			case 47:
				return nil, errors.New("目标机的 8687 或 8688 端口已占用，未安装。请先检查现有服务")
			case 46:
				return nil, errors.New("目标已安装，但无法开启计量，请检查目标机版本或取消计量选项")
			case 45:
				return nil, errors.New("未能开启回环管理端口 8688，请检查端口占用")
			}
		}
		return nil, fmt.Errorf("SSH 操作未完成，请检查连接、主机身份和执行权限（%v）", err)
	}
	return bytes.TrimSpace(out.buf.Bytes()), nil
}
