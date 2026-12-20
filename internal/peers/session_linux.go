package peers

import (
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"syscall"
	"time"
)

// This abstract socket exists only during the lifetime of a loopback peer
// listener. The selector is public. Authentication is by kernel credentials
// and the same pinned TLS identities and grants as on the TCP listener.
func sessionAddress(pid int, selector [32]byte) *net.UnixAddr {
	return &net.UnixAddr{Net: "unix", Name: "@realmctl-peer-v1." + strconv.Itoa(pid) + "." + hex.EncodeToString(selector[:])}
}

func sameOwner(conn *net.UnixConn, pid int) bool {
	raw, err := conn.SyscallConn()
	if err != nil {
		return false
	}
	var cred *syscall.Ucred
	err = raw.Control(func(fd uintptr) {
		cred, _ = syscall.GetsockoptUcred(int(fd), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	})
	return err == nil && cred != nil && int(cred.Uid) == os.Geteuid() && (pid == 0 || int(cred.Pid) == pid)
}

type sessionListener struct{ *net.UnixListener }

func (ln sessionListener) Accept() (net.Conn, error) {
	for {
		c, err := ln.AcceptUnix()
		if err != nil {
			return nil, err
		}
		if sameOwner(c, 0) {
			return c, nil
		}
		_ = c.Close()
	}
}

func listenSession(selector [32]byte) net.Listener {
	ln, err := net.ListenUnix("unix", sessionAddress(os.Getpid(), selector))
	if err != nil {
		return nil
	}
	return sessionListener{ln}
}

// RunSession is an internal, single-use SSH command. It cannot select a
// hostname, port, file or local owner API. No credentials are read on disk.
func RunSession(servicePID string) error {
	pid, err := strconv.Atoi(servicePID)
	if err != nil || pid <= 1 || strconv.Itoa(pid) != servicePID {
		return errors.New("无效的 realmctl 服务进程")
	}
	self, err := os.Stat("/proc/self/exe")
	daemon, e := os.Stat("/proc/" + servicePID + "/exe")
	if err != nil || e != nil || !os.SameFile(self, daemon) {
		return errors.New("realmctl 服务程序已改变")
	}
	// An incomplete header must not leave an idle helper behind. The
	// normal connection lifetime is then bounded by the server timeouts.
	timer := time.AfterFunc(15*time.Second, func() { _ = os.Stdin.Close() })
	var selector [32]byte
	_, err = io.ReadFull(os.Stdin, selector[:])
	if !timer.Stop() || err != nil {
		return errors.New("未收到完整的服务标识")
	}
	conn, err := net.DialUnix("unix", nil, sessionAddress(pid, selector))
	if err != nil {
		return errors.New("realmctl 管理会话未启用")
	}
	defer conn.Close()
	if !sameOwner(conn, pid) {
		return errors.New("realmctl 服务身份不符")
	}
	if _, err := io.WriteString(os.Stdout, sessionGreeting); err != nil {
		return err
	}
	go func() {
		_, _ = io.Copy(conn, os.Stdin)
		_ = conn.CloseWrite()
	}()
	_, err = io.Copy(os.Stdout, conn)
	return err
}
