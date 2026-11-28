//go:build unix

package supervise

import (
	"os/exec"
	"syscall"
)

func setGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killGroup(pid int, sig syscall.Signal) error {
	return syscall.Kill(-pid, sig)
}

func killPid(pid int, sig syscall.Signal) error {
	return syscall.Kill(pid, sig)
}

func sigTerm() syscall.Signal { return syscall.SIGTERM }

func sigKill() syscall.Signal { return syscall.SIGKILL }
