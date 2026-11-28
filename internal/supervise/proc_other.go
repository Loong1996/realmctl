//go:build !unix

package supervise

import (
	"os"
	"os/exec"
	"syscall"
)

func setGroup(cmd *exec.Cmd) {}

func killGroup(pid int, sig syscall.Signal) error {
	return killPid(pid, sig)
}

func killPid(pid int, sig syscall.Signal) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}

func sigTerm() syscall.Signal { return syscall.SIGTERM }

func sigKill() syscall.Signal { return syscall.SIGKILL }
