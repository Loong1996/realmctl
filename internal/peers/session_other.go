//go:build !linux

package peers

import (
	"errors"
	"net"
)

func listenSession([32]byte) net.Listener { return nil }

func RunSession(string) error {
	return errors.New("SSH 专用管理会话需要 Linux 目标机")
}
