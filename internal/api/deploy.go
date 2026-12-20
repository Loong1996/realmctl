package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"realmctl/internal/install"
	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/peers"
	"realmctl/internal/sshlink"
)

type SSHJob struct {
	inventory string
	Pair      string       `json:"pair,omitempty"`
	Action    string       `json:"action,omitempty"`
	Preview   bool         `json:"preview,omitempty"`
	Parallel  int          `json:"parallel,omitempty"`
	Version   string       `json:"version,omitempty"`
	CanApply  bool         `json:"can_apply,omitempty"`
	Expires   string       `json:"expires,omitempty"`
	Warning   string       `json:"warning,omitempty"`
	Updated   string       `json:"updated,omitempty"`
	ID        string       `json:"id"`
	Install   bool         `json:"install"`
	Done      bool         `json:"done"`
	Items     []SSHJobItem `json:"items"`
}

type SSHJobItem struct {
	Existing      bool   `json:"existing,omitempty"`
	SSHMode       string `json:"ssh_mode,omitempty"`
	linkRevision  string // stays in the in-memory approval only
	NeedsAdoption bool   `json:"needs_adoption,omitempty"`
	Directory     string `json:"directory,omitempty"`
	DataDir       string `json:"data_dir,omitempty"`
	Listen        string `json:"listen,omitempty"`
	Rules         int    `json:"rules,omitempty"`
	Linked        bool   `json:"linked,omitempty"`
	Pair          string `json:"pair,omitempty"`
	Same          bool   `json:"same_build,omitempty"`
	Adopted       bool   `json:"adopted,omitempty"`
	Task          string `json:"task,omitempty"`
	Arch          string `json:"arch,omitempty"`
	From          string `json:"from,omitempty"`
	To            string `json:"to,omitempty"`
	Digest        string `json:"digest,omitempty"`
	Outcome       string `json:"outcome,omitempty"`
	Host          string `json:"host"`
	Stage         string `json:"stage"`
	Error         string `json:"error,omitempty"`
	Server        string `json:"server,omitempty"`
}

type deploymentQueue struct {
	sync.Mutex
	last     *SSHJob
	latest   *SSHJob // last applied update, independent of later previews or installations
	approval *updateApproval
}

func (q *deploymentQueue) snapshot() *SSHJob {
	q.Lock()
	defer q.Unlock()
	return copyRollout(q.last)
}
func copyRollout(job *SSHJob) *SSHJob {
	if job == nil {
		return nil
	}
	copyJob := *job
	copyJob.Items = append([]SSHJobItem(nil), job.Items...)
	return &copyJob
}
func (s *Server) sshInventory(w http.ResponseWriter, r *http.Request) {
	routes, err := sshlink.Routes(s.Engine.DataDir)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("ETag", `"`+routes.Revision+`"`)
	writeJSON(w, 200, map[string]any{"hosts": routes.Hosts, "profiles": routes.Profiles, "jumps": routes.Jumps, "revision": routes.Revision, "job": s.deployments.snapshot(), "supports_updates": true, "supports_adoption": true, "supports_ssh_session": true})
}

func (s *Server) installStatus(w http.ResponseWriter, r *http.Request) {
	job := s.deployments.snapshot()
	if job == nil || job.ID != r.PathValue("id") {
		job = s.deployments.applied()
	}
	if job == nil || job.ID != r.PathValue("id") {
		writeErr(w, 404, "任务已结束或已被新的任务替换，请刷新服务器列表")
		return
	}
	writeJSON(w, 200, job)
}

func (s *Server) startInstall(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hosts    []string `json:"hosts"`
		Revision string   `json:"revision"`
		Install  bool     `json:"install"`
		Role     string   `json:"role"`
		Group    string   `json:"group"`
		Metering bool     `json:"metering"`
		Deps     bool     `json:"deps"`
	}
	if err := readTargetBody(w, r, &in); err != nil || in.Deps && !in.Install || len(in.Hosts) < 1 || len(in.Hosts) > 64 || (in.Role != peers.Manage && in.Role != peers.Read) {
		writeErr(w, 400, "请选择 1 到 64 台已授权主机并指定权限")
		return
	}
	in.Group = strings.TrimSpace(in.Group)
	if len([]rune(in.Group)) > 64 || strings.IndexFunc(in.Group, unicode.IsControl) >= 0 {
		writeErr(w, 400, "分组名称最多 64 个字符")
		return
	}
	routes, err := sshlink.Routes(s.Engine.DataDir)
	if err != nil || in.Revision != "" && in.Revision != routes.Revision {
		writeErr(w, 409, "SSH 清单已更改或不可用，请刷新后重新选择")
		return
	}
	job := &SSHJob{ID: model.NewToken(), Install: in.Install, inventory: routes.Revision}
	seen := map[string]bool{}
	for _, host := range in.Hosts {
		if seen[host] || sshlink.Allowed(s.Engine.DataDir, host) != nil {
			writeErr(w, 400, "SSH 主机重复或不在授权清单中")
			return
		}
		seen[host] = true
		job.Items = append(job.Items, SSHJobItem{Host: host, Stage: "等待处理"})
	}
	q := &s.deployments
	q.Lock()
	if q.last != nil && !q.last.Done {
		q.Unlock()
		writeErr(w, 409, "已有任务进行中，请等待当前任务结束")
		return
	}
	q.last = job
	q.approval = nil
	q.Unlock()
	writeJSON(w, http.StatusAccepted, q.snapshot())
	go s.runInstall(job, in.Role == peers.Manage, in.Metering, in.Deps, in.Group)
}

func (s *Server) runInstall(job *SSHJob, manage, metering, deps bool, group string) {
	bundles := &install.Payloads{Dir: s.Engine.ExeDir}
	q := &s.deployments
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i := range job.Items {
		slots <- struct{}{}
		wg.Add(1)
		go func(item *SSHJobItem) {
			defer wg.Done()
			defer func() { <-slots }()
			ctx, cancel := context.WithTimeout(sshlink.PinInventory(context.Background(), job.inventory), 5*time.Minute)
			defer cancel()
			stage := func(name string) { q.Lock(); item.Stage = name; q.Unlock() }
			var err error
			if !job.Install {
				stage("检查主机和权限")
				var info sshlink.Inspection
				info, err = sshlink.Inspect(ctx, s.Engine.DataDir, item.Host)
				if err == nil {
					status := "可安装"
					if info.Existing {
						status = "已安装，可重新配对"
					}
					q.Lock()
					item.Arch, item.Existing = info.Arch, info.Existing
					item.Stage = "Linux " + info.Arch + " · " + status
					q.Unlock()
				}
			} else {
				var code string
				code, err = sshlink.Bootstrap(ctx, s.Engine.DataDir, item.Host, bundles, manage, metering, deps, stage)
				if err == nil {
					stage("通过 SSH 验证双向证书")
					var v peers.ServerView
					name := item.Host
					for _, before := range s.Engine.Store.Snapshot().Servers {
						if before.SSH == item.Host {
							name = before.Name
							break
						}
					}
					if len([]rune(name)) > 64 {
						name = ""
					}
					v, err = s.Peers.ConnectManagedSSH(ctx, code, name, item.Host)
					if err == nil {
						q.Lock()
						item.Server = v.ID
						item.SSHMode = v.SSHMode
						item.Stage = "已配对"
						q.Unlock()
						if group != "" {
							if e := s.Peers.Group(v.ID, group); e != nil {
								err = errors.New("已配对，未能设置分组，请在服务器列表设置")
							}
						}
					} else {
						err = errors.New("服务已安装，配对未完成。" + err.Error())
					}
				}
			}
			if err != nil {
				q.Lock()
				item.NeedsAdoption = errors.Is(err, sshlink.ErrExisting)
				item.Error = err.Error()
				item.Stage = "失败"
				q.Unlock()
			}
			if job.Install {
				_ = s.Engine.Store.Update(func(st *model.State) error {
					model.AddEvent(st, "info", "SSH 安装 "+item.Host+" · "+item.Stage)
					return nil
				})
			}
		}(&job.Items[i])
	}
	wg.Wait()
	q.Lock()
	job.Done = true
	q.Unlock()
}

// Only an owner may choose between existing inventory entries. Updating the
// route invalidates any staged upgrade that was inspected via the old path.
func (s *Server) setJump(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target   string `json:"target"`
		Via      string `json:"via"`
		Revision string `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可以设置 SSH 跳板")
		return
	}
	if appBody(r, &req, 4096) != 0 || !req.Confirm || req.Target == "" || req.Revision == "" {
		writeErr(w, 400, "请核对并确认目标、跳板与清单版本")
		return
	}
	q := &s.deployments
	q.Lock()
	if q.last != nil && !q.last.Done {
		q.Unlock()
		writeErr(w, 409, "已有安装或升级任务进行中，暂时不能切换跳板")
		return
	}
	err := sshlink.SetJump(s.Engine.DataDir, req.Target, req.Via, req.Revision)
	if err == nil {
		q.approval = nil
		if q.last != nil && q.last.Preview {
			q.last.CanApply = false
		}
	}
	q.Unlock()
	if err != nil {
		code := 400
		if errors.Is(err, sshlink.ErrChanged) {
			code = 412
		}
		writeErr(w, code, err.Error())
		return
	}
	s.Peers.ResetSSHPools()
	for _, p := range s.Engine.Store.Snapshot().Servers {
		if p.SSH == req.Target {
			s.fleetCache.invalidate(p.ID)
		}
	}
	_ = s.apps.Record(integration.Audit{Subject: "owner", Action: "ssh.jump", Code: 200})
	s.sshInventory(w, r)
}
