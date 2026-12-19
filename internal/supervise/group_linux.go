package supervise

import "syscall"

// Release the old listeners even if the daemon itself is killed. A restarted
// daemon can then apply the current policy before starting the next process.
func groupAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}
