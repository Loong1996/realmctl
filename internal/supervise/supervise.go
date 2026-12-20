package supervise

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"realmctl/internal/storage"
)

// Unit owns a single listening port. Both transports on it have one owner.
// Config contains only generated Realm options, never account credentials.
type Unit struct {
	Port              int
	TCP, UDP          bool
	Config, Signature string
}

type RunSpec struct {
	Bin       string
	Args      []string
	Dir       string
	LogPath   string
	Want      bool
	Signature string
	Units     []Unit
	Hold      bool // report existing listeners without applying a rejected plan
}
type RunStatus struct {
	Running                bool
	PID                    int // primary process retained for older status clients
	PIDs                   []int
	Ports                  map[int]int
	Started, Stopped, Kept int
	Failed                 []int
	Error                  string
}

// Each stream has one writer for the entire supervisor. Concurrent workers
// share rotation, disk-pressure protection and a single retention budget.
type sharedLog struct {
	mu     sync.Mutex
	writer *storage.Writer
}

func (l *sharedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.writer.Write(p)
}
func (l *sharedLog) close() { l.mu.Lock(); defer l.mu.Unlock(); _ = l.writer.Close() }

type Supervisor struct {
	mu sync.Mutex
	// A single-process configuration uses key 0, all other keys are ports.
	workers        map[int]*proc
	stdout, stderr *sharedLog
}

type proc struct {
	cmd       *exec.Cmd
	done      chan struct{}
	signature string
}

func New() *Supervisor { return &Supervisor{workers: map[int]*proc{}} }

func (s *Supervisor) start(spec RunSpec, unit Unit) (*proc, error) {
	if _, err := os.Stat(spec.Bin); err != nil {
		return nil, fmt.Errorf("找不到 realm：%s", spec.Bin)
	}
	if s.stdout == nil {
		s.stdout = &sharedLog{writer: storage.NewWriter(filepath.Join(spec.Dir, storage.NormalLog))}
		s.stderr = &sharedLog{writer: storage.NewWriter(spec.LogPath)}
	}
	cmd := exec.Command(spec.Bin, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Stdout = s.stdout
	cmd.Stderr = s.stderr
	cmd.WaitDelay = 2 * time.Second
	setGroup(cmd)
	// Prevent an inherited REALM_CONF from superseding the managed config.
	cmd.Env = make([]string, 0, len(os.Environ())+1)
	for _, item := range os.Environ() {
		if !strings.HasPrefix(item, "REALM_CONF=") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	if unit.Port != 0 {
		f, err := configFile(spec.Dir, unit.Config)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		cmd.Args = []string{spec.Bin, "-c", "/proc/self/fd/3"}
		cmd.ExtraFiles = []*os.File{f}
		if os.Getenv("TOKIO_WORKER_THREADS") == "" {
			cmd.Env = append(cmd.Env, "TOKIO_WORKER_THREADS=1")
		}
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &proc{cmd: cmd, done: make(chan struct{}), signature: unit.Signature}
	go func() { _ = cmd.Wait(); close(p.done) }()
	return p, nil
}

func (s *Supervisor) Reconcile(spec RunSpec) RunStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if spec.Hold {
		return s.status(RunStatus{})
	}
	if !spec.Want {
		n := len(s.workers)
		s.stopLocked()
		return RunStatus{Stopped: n}
	}
	units := spec.Units
	if len(units) == 0 {
		units = []Unit{{Signature: spec.Signature}}
	}
	desired := make(map[int]Unit, len(units))
	for _, u := range units {
		desired[u.Port] = u
	}
	var res RunStatus
	toStop := []*proc{}
	for port, p := range s.workers {
		if u, ok := desired[port]; ok && u.Signature == p.signature && p.alive() {
			res.Kept++
			continue
		}
		delete(s.workers, port)
		toStop = append(toStop, p)
		res.Stopped++
	}
	stopAll(toStop)
	if s.workers == nil {
		s.workers = map[int]*proc{}
	}
	added := map[int]*proc{}
	for _, u := range units {
		if s.workers[u.Port] != nil {
			continue
		}
		p, err := s.start(spec, u)
		if err != nil {
			if res.Error == "" {
				res.Error = err.Error()
			}
			if u.Port != 0 {
				res.Failed = append(res.Failed, u.Port)
			}
			continue
		}
		res.Started++
		s.workers[u.Port] = p
		if u.Port != 0 {
			added[u.Port] = p
		}
	}
	if len(added) > 0 {
		bad := waitForPorts(added, desired)
		if len(bad) > 0 {
			failed := []*proc{}
			for _, port := range bad {
				failed = append(failed, s.workers[port])
				delete(s.workers, port)
			}
			stopAll(failed)
			res.Failed = append(res.Failed, bad...)
		}
	}
	if len(res.Failed) > 0 {
		sort.Ints(res.Failed)
		msg := fmt.Sprintf("端口 %v 未能启动，请检查监听地址、端口占用和 Realm 日志", res.Failed[:min(8, len(res.Failed))])
		if res.Error != "" {
			msg += "。" + res.Error
		}
		res.Error = msg
	}
	return s.status(res)
}

func (s *Supervisor) status(res RunStatus) RunStatus {
	var ports []int
	for port, p := range s.workers {
		if p.alive() {
			ports = append(ports, port)
		}
	}
	sort.Ints(ports)
	for _, port := range ports {
		pid := s.workers[port].cmd.Process.Pid
		res.PIDs = append(res.PIDs, pid)
		if port != 0 {
			if res.Ports == nil {
				res.Ports = map[int]int{}
			}
			res.Ports[port] = pid
		}
	}
	if len(res.PIDs) > 0 {
		res.PID = res.PIDs[0]
		res.Running = true
	}
	return res
}

// StopPorts is the fail-closed path for newly exhausted quotas. A single
// worker cannot exclude a port without stopping the entire old process.
func (s *Supervisor) StopPorts(ports []int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.workers[0] != nil {
		return false
	}
	var removed []*proc
	for _, port := range ports {
		if p := s.workers[port]; p != nil {
			removed = append(removed, p)
			delete(s.workers, port)
		}
	}
	stopAll(removed)
	return true
}

func (s *Supervisor) Exited() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.workers {
		if !p.alive() {
			return true
		}
	}
	return false
}

func (s *Supervisor) LogFailed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stdout != nil && (s.stdout.writer.Failed() || s.stderr.writer.Failed())
}
func (s *Supervisor) Stop() { s.mu.Lock(); defer s.mu.Unlock(); s.stopLocked() }
func (s *Supervisor) stopLocked() {
	var all []*proc
	for port, p := range s.workers {
		all = append(all, p)
		delete(s.workers, port)
	}
	stopAll(all)
	if s.stdout != nil {
		s.stdout.close()
		s.stderr.close()
		s.stdout, s.stderr = nil, nil
	}
}

func stopAll(all []*proc) {
	// Send all termination signals together so timeouts do not scale with
	// rule count, including when a faulty worker ignores SIGTERM.
	for _, p := range all {
		if p.alive() {
			pid := p.cmd.Process.Pid
			_ = killGroup(pid, sigTerm())
			_ = killPid(pid, sigTerm())
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for _, p := range all {
		if p.alive() && !waitDone(p, time.Until(deadline)) && p.alive() {
			pid := p.cmd.Process.Pid
			_ = killGroup(pid, sigKill())
			_ = killPid(pid, sigKill())
		}
	}
	deadline = time.Now().Add(2 * time.Second)
	for _, p := range all {
		if p.alive() {
			waitDone(p, time.Until(deadline))
		}
	}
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
