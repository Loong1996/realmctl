package sshlink

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type HostIdentity struct {
	Algorithm   string `json:"algorithm"`
	Fingerprint string `json:"fingerprint"`
}

type revisionKey struct{}

func PinInventory(ctx context.Context, revision string) context.Context {
	return context.WithValue(ctx, revisionKey{}, revision)
}
func checkRevision(ctx context.Context, v InventoryView) error {
	if expected, _ := ctx.Value(revisionKey{}).(string); expected != "" && expected != v.Revision {
		return ErrChanged
	}
	return nil
}

var (
	errConnect = errors.New("无法连接目标机的 SSH 服务，请检查地址、端口或跳板")
	errHostKey = errors.New("SSH 主机指纹与已确认的记录不一致，已阻止登录。请从可信终端核对")
	errAuth    = errors.New("SSH 登录失败，请检查账号、凭据和目标机允许的登录方式")
	errTimeout = errors.New("SSH 连接超时或操作已取消")
)

// Hold the parent SSH connection for the lifetime of its forwarded channel.
type forwarded struct {
	net.Conn
	client *ssh.Client
	done   sync.Once
}

func (c *forwarded) Close() error {
	c.done.Do(func() { _ = c.client.Close(); _ = c.Conn.Close() })
	return nil
}
func channel(ctx context.Context, client *ssh.Client, address string, final bool) (net.Conn, error) {
	ch, err := client.DialContext(ctx, "tcp", address)
	if err != nil {
		_ = client.Close()
		var failure *ssh.OpenChannelError
		if final && errors.As(err, &failure) && failure.Reason == ssh.Prohibited {
			return nil, ErrForwardDenied
		}
		return nil, errors.New("SSH 登录成功，但无法转发到指定端口，请核对目标监听和 SSH 转发权限")
	}
	return &forwarded{Conn: ch, client: client}, nil
}

func (v InventoryView) socket(ctx context.Context, dir, address, via string) (net.Conn, error) {
	if via == "" {
		conn, err := (&net.Dialer{Timeout: 8 * time.Second, KeepAlive: 15 * time.Second}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, errConnect
		}
		return conn, nil
	}
	if !v.contains(via) || v.Jumps[via] != "" {
		return nil, errRoute
	}
	if !v.profiles[via].native() {
		// The address is always a validated profile endpoint. This internal
		// channel only carries the target's SSH handshake and session.
		return v.systemPipe(dir, via, address, true)
	}
	client, err := v.connect(ctx, dir, via)
	if err != nil {
		return nil, err
	}
	return channel(ctx, client, address, false)
}

// A read-only handshake stops at the server key. No login credential for
// the new target is loaded or sent. Trust is a separate explicit action.
func Fingerprint(ctx context.Context, dir, host string, port int, via string) (HostIdentity, error) {
	var id HostIdentity
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if err := validateHost(host, port); err != nil {
		return id, err
	}
	v, err := Routes(dir)
	if err != nil {
		return id, err
	}
	if err = checkRevision(ctx, v); err != nil {
		return id, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	addr := (Profile{Host: host, Port: port}).Addr()
	conn, err := v.socket(ctx, dir, addr, via)
	if err != nil {
		return id, err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	seen := errors.New("host identity received")
	cfg := &ssh.ClientConfig{User: "realmctl", HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		id = HostIdentity{Algorithm: key.Type(), Fingerprint: ssh.FingerprintSHA256(key)}
		return seen
	}}
	_, _, _, err = ssh.NewClientConn(conn, addr, cfg)
	if id.Fingerprint == "" || !errors.Is(err, seen) {
		return HostIdentity{}, errConnect
	}
	return id, nil
}

func (v InventoryView) connect(ctx context.Context, dir, target string) (*ssh.Client, error) {
	via, err := v.route(dir, target)
	if err != nil {
		return nil, err
	}
	row := v.profiles[target]
	if !row.native() {
		return nil, errRoute
	}
	c, err := row.credential(dir)
	if err != nil {
		return nil, err
	}
	cfg := &ssh.ClientConfig{User: row.User, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if ssh.FingerprintSHA256(key) != row.Fingerprint {
			return errHostKey
		}
		return nil
	}}
	if row.Auth == ProfileKey {
		signer, e := c.signer()
		if e != nil {
			return nil, errSecret
		}
		cfg.Auth = []ssh.AuthMethod{ssh.PublicKeys(signer)}
	} else {
		cfg.Auth = []ssh.AuthMethod{ssh.Password(c.Password)}
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	conn, err := v.socket(ctx, dir, row.Addr(), via)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	client, channels, requests, err := ssh.NewClientConn(conn, row.Addr(), cfg)
	stop()
	if err != nil || ctx.Err() != nil {
		_ = conn.Close()
		if ctx.Err() != nil {
			return nil, errTimeout
		}
		if errors.Is(err, errHostKey) {
			return nil, errHostKey
		}
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, errAuth
		}
		return nil, errConnect
	}
	return ssh.NewClient(client, channels, requests), nil
}

func (v InventoryView) dialManaged(ctx context.Context, dir, target, forward string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	client, err := v.connect(ctx, dir, target)
	if err != nil {
		return nil, err
	}
	return channel(ctx, client, forward, true)
}

func (v InventoryView) executeManaged(ctx context.Context, dir, host, script string, in io.Reader, out, diagnostic io.Writer) (int, error) {
	client, err := v.connect(ctx, dir, host)
	if err != nil {
		return 0, err
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	session, err := client.NewSession()
	if err != nil {
		return 0, errors.New("目标机未允许 SSH 执行安装和检查操作")
	}
	defer session.Close()
	session.Stdout = out
	session.Stderr = diagnostic
	session.Stdin = in
	// All callers use fixed, reviewed scripts. Any uploaded program only
	// travels on the session's stdin, independently from SSH authentication.
	err = session.Run(script)
	if err == nil {
		return 0, nil
	}
	if ctx.Err() != nil {
		return 0, errTimeout
	}
	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return exit.ExitStatus(), errors.New("目标机拒绝或未完成 SSH 操作")
	}
	return 0, errors.New("SSH 会话中断，请重新核对目标机状态")
}

// TestLogin authenticates without provisioning or changing the remote host.
// A jump-only user need not be authorized to run shell commands.
func TestLogin(ctx context.Context, dir, target string) error {
	v, err := Routes(dir)
	if err != nil {
		return err
	}
	if err = checkRevision(ctx, v); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if v.profiles[target].native() {
		client, e := v.connect(ctx, dir, target)
		if e != nil {
			return e
		}
		_ = client.Close()
		return nil
	}
	_, err = run(ctx, dir, target, "true", nil)
	return err
}
