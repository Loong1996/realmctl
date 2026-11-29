package supervise

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"
)

type RunSpec struct {
	Bin       string
	Args      []string
	Dir       string
	LogPath   string
	Want      bool
	Signature string
}

type RunStatus struct {
	Running bool
	PID     int
	Error   string
}

type Supervisor struct {
	mu   sync.Mutex
	proc *proc
}

type proc struct {
	cmd       *exec.Cmd
	done      chan struct{}
	err       error
	signature string
	log       *os.File
}

func New() *Supervisor { return &Supervisor{} }

func (s *Supervisor) Reconcile(spec RunSpec) RunStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !spec.Want {
		s.stopLocked()
		return RunStatus{}
	}
	if s.proc != nil && s.proc.alive() && s.proc.signature == spec.Signature {
		return RunStatus{Running: true, PID: s.proc.cmd.Process.Pid}
	}
	s.stopLocked()
	if _, err := os.Stat(spec.Bin); err != nil {
		return RunStatus{Error: "找不到 realm：" + spec.Bin}
	}
	logf, err := os.OpenFile(spec.LogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return RunStatus{Error: err.Error()}
	}
	cmd := exec.Command(spec.Bin, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Stdout = logf
	cmd.Stderr = logf
	setGroup(cmd)
	if err := cmd.Start(); err != nil {
		logf.Close()
		return RunStatus{Error: err.Error()}
	}
	p := &proc{cmd: cmd, done: make(chan struct{}), signature: spec.Signature, log: logf}
	s.proc = p
	go func() {
		err := cmd.Wait()
		logf.Close()
		p.err = err
		close(p.done)
	}()
	return RunStatus{Running: true, PID: cmd.Process.Pid}
}

func (s *Supervisor) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

func (s *Supervisor) stopLocked() {
	if s.proc == nil {
		return
	}
	p := s.proc
	s.proc = nil
	if !p.alive() || p.cmd == nil || p.cmd.Process == nil {
		return
	}
	pid := p.cmd.Process.Pid
	_ = killGroup(pid, sigTerm())
	_ = killPid(pid, sigTerm())
	if waitDone(p, 2*time.Second) || !p.alive() {
		return
	}
	_ = killGroup(pid, sigKill())
	_ = killPid(pid, sigKill())
	waitDone(p, 2*time.Second)
}

func waitDone(p *proc, d time.Duration) bool {
	select {
	case <-p.done:
		return true
	case <-time.After(d):
		return false
	}
}

func (p *proc) alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func FormatExit(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%v", err)
}
