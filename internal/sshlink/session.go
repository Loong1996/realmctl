package sshlink

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"golang.org/x/crypto/ssh"
)

// An administrator has already approved realmctl installation or adoption.
// Only the running, root-owned service executable can handle the dedicated
// session. Never resolve a program from the login user's working directory.
// The client supplies a fixed-size service selector on stdin, no arguments.
const peerSession = `set -eu
PATH=/usr/sbin:/usr/bin:/sbin:/bin
export PATH
pid=$(systemctl show -p MainPID --value realmctl.service)
case "$pid" in ''|0|1|*[!0-9]*) exit 57;; esac
test "$(stat -c %u "/proc/$pid")" = 0 || exit 57
exec 7<"/proc/$pid/exe"
exe=$(readlink /proc/self/fd/7)
case "$exe" in /*/realmctl) ;; *) exit 57;; esac
test -f /proc/self/fd/7 || exit 57
case "$(stat -Lc '%u:%a' /proc/self/fd/7)" in 0:[57][0145][0145]) ;; *) exit 57;; esac
exec /proc/self/fd/7 managed-session "$pid"`

var (
	ErrForwardDenied = errors.New("SSH 已登录，目标机不允许端口转发")
	ErrSession       = errors.New("无法启动 realmctl 专用会话，请检查目标机服务版本和 SSH 管理员命令权限")
)

// PeerError exposes only locally defined diagnostics, never SSH stderr.
func PeerError(err error) error {
	for _, known := range []error{ErrChanged, errHostKey, errAuth, errConnect, errTimeout, errSecret, errRoute, ErrSession, ErrForwardDenied} {
		if errors.Is(err, known) {
			return known
		}
	}
	return errors.New("无法建立 SSH 管理连接，请核对主机指纹、登录凭据和回环管理监听")
}

// DialSession opens the product's SSH command only. No general-purpose
// destination, command, proxy option or path is accepted from the caller.
func DialSession(ctx context.Context, dir, target, address string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !managementPort(address) {
		return nil, ErrSession
	}
	v, err := Routes(dir)
	if err != nil {
		return nil, err
	}
	if err = checkRevision(ctx, v); err != nil {
		return nil, err
	}
	script := privileged(peerSession)
	if !v.profiles[target].native() {
		cmd, err := v.systemCommand(context.Background(), dir, target, "", script, false)
		if err != nil {
			return nil, err
		}
		return commandPipe(cmd, false)
	}
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	client, err := v.connect(ctx, dir, target)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	conn, err := sessionPipe(client, script)
	if err != nil {
		_ = client.Close()
		return nil, ErrSession
	}
	if ctx.Err() != nil {
		_ = conn.Close()
		return nil, errTimeout
	}
	return conn, nil
}

func sessionPipe(client *ssh.Client, script string) (net.Conn, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		return nil, err
	}
	local, remote := net.Pipe()
	session.Stdin = remote
	session.Stderr = io.Discard
	if err := session.Start(script); err != nil {
		_ = remote.Close()
		_ = local.Close()
		_ = session.Close()
		return nil, err
	}
	conn := &forwarded{Conn: local, client: client}
	go func() {
		_, _ = io.Copy(remote, stdout)
		_ = remote.Close() // unblock the SSH library's stdin copy before Wait
		_ = session.Wait()
		_ = conn.Close()
	}()
	return conn, nil
}
