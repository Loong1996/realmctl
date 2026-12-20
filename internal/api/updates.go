package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"realmctl/internal/install"
	"realmctl/internal/model"
	"realmctl/internal/peers"
	"realmctl/internal/sshlink"
	"realmctl/internal/store"
	"realmctl/internal/upgrade"
)

const updateRecord = "ssh-upgrade.json"

type updateApproval struct {
	expires time.Time
	plans   []*sshlink.UpdatePlan
}

func (q *deploymentQueue) applied() *SSHJob {
	q.Lock()
	defer q.Unlock()
	return copyRollout(q.latest)
}
func (s *Server) lastUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"job": s.deployments.applied()})
}

func (q *deploymentQueue) persist(dir string) bool {
	q.latest.Updated = model.Stamp(time.Now())
	raw, err := json.Marshal(q.latest)
	if err != nil || store.WritePrivate(filepath.Join(dir, updateRecord), raw) != nil {
		q.latest.Warning = "升级记录写入失败，请检查管理端数据目录。后续批次已暂停。"
		return false
	}
	return true
}

// On startup never replay a plan loaded from disk. An owner may explicitly
// ask to fetch the receipts of workers that had already been dispatched.
func (q *deploymentQueue) loadUpdate(dir string) {
	if dir == "" {
		return
	}
	path := filepath.Join(dir, updateRecord)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return
	}
	raw, err := os.ReadFile(path)
	var job SSHJob
	if err != nil || json.Unmarshal(raw, &job) != nil || !upgrade.ValidID(job.ID) || job.Preview || len(job.Items) == 0 || len(job.Items) > 64 || job.Action != upgrade.Upgrade && job.Action != upgrade.Rollback && job.Action != upgrade.Adopt {
		return
	}
	job.CanApply = false
	if !job.Done {
		for i := range job.Items {
			row := &job.Items[i]
			switch row.Outcome {
			case "running":
				row.finish("unknown", "管理端重启，请查询目标机回执")
			case "queued":
				row.finish("skipped", "管理端重启，未执行")
			}
		}
		job.Done = true
	}
	q.last, q.latest = &job, &job
}

func (s *Server) previewUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Hosts    []string `json:"hosts"`
		Pair     string   `json:"pair"`
		Revision string   `json:"revision"`
		Action   string   `json:"action"`
		Version  string   `json:"version"`
		Parallel int      `json:"parallel"`
	}
	if readTargetBody(w, r, &in) != nil || len(in.Hosts) < 1 || len(in.Hosts) > 64 || in.Action != upgrade.Upgrade && in.Action != upgrade.Rollback && in.Action != upgrade.Adopt {
		writeErr(w, 400, "请选择接管、升级或回滚，以及 1 到 64 台 SSH 主机")
		return
	}
	if in.Version == "" {
		in.Version = "current"
	}
	if in.Action == upgrade.Adopt {
		if in.Version != "current" || (in.Pair != "keep" && in.Pair != peers.Read && in.Pair != peers.Manage) {
			writeErr(w, 400, "接管时请使用管理端当前版本，明确选择保留授权、只读或可管理")
			return
		}
	} else if in.Pair != "" {
		writeErr(w, 400, "普通升级和回滚不更改配对")
		return
	}
	if in.Parallel == 0 {
		in.Parallel = 1
	}
	if in.Parallel < 1 || in.Parallel > 3 || !upgrade.ValidVersion(in.Version) || in.Action == upgrade.Rollback && in.Version != "current" {
		writeErr(w, 400, "并行数仅支持 1 至 3，升级版本可用 current、latest 或 v主.次.修订")
		return
	}
	routes, err := sshlink.Routes(s.Engine.DataDir)
	if err != nil || in.Revision != "" && in.Revision != routes.Revision {
		writeErr(w, 409, "SSH 清单已更改或不可用，请刷新后重新选择")
		return
	}
	job := &SSHJob{Pair: in.Pair, inventory: routes.Revision, ID: model.NewToken(), Action: in.Action, Version: in.Version, Preview: true, Parallel: in.Parallel}
	seen := map[string]bool{}
	for _, host := range in.Hosts {
		if seen[host] || sshlink.Allowed(s.Engine.DataDir, host) != nil {
			writeErr(w, 400, "SSH 主机重复或不在授权清单中")
			return
		}
		seen[host] = true
		job.Items = append(job.Items, SSHJobItem{Host: host, Stage: "等待检查"})
	}
	q := &s.deployments
	q.Lock()
	if q.last != nil && !q.last.Done {
		q.Unlock()
		writeErr(w, 409, "已有 SSH 任务进行中")
		return
	}
	q.last, q.approval = job, nil
	q.Unlock()
	writeJSON(w, 202, q.snapshot())
	go s.planUpdates(job)
}

// Bind confirmation only to the relevant peer links. Pairing an unrelated
// host (for instance in an earlier batch) must not invalidate this row.
func linkRevision(servers []model.LinkedServer, host, id string) string {
	var matches []model.LinkedServer
	for _, v := range servers {
		if v.ID == id || v.SSH == host {
			matches = append(matches, v)
		}
	}
	raw, _ := json.Marshal(matches)
	return upgrade.Digest(raw)
}

func (s *Server) planUpdates(job *SSHJob) {
	q := &s.deployments
	packages := &install.FleetPackages{Dir: s.Engine.ExeDir, Version: job.Version}
	plans := make([]*sshlink.UpdatePlan, len(job.Items))
	expected := map[string]string{}
	known := map[string]bool{}
	servers := s.Engine.Store.Snapshot().Servers
	for _, linked := range servers {
		known[linked.ID] = true
		if linked.SSH != "" {
			expected[linked.SSH] = linked.ID
		}
	}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for i := range job.Items {
		slots <- struct{}{}
		wg.Add(1)
		go func(i int) {
			defer func() { <-slots; wg.Done() }()
			ctx, cancel := context.WithTimeout(sshlink.PinInventory(context.Background(), job.inventory), 4*time.Minute)
			defer cancel()
			row := &job.Items[i]
			q.Lock()
			row.Stage = "检查托管服务、身份和版本"
			if job.Action == upgrade.Adopt {
				row.Stage = "核对现有服务、实际程序和数据目录"
			}
			q.Unlock()
			plan, err := sshlink.PlanUpdate(ctx, s.Engine.DataDir, row.Host, job.Action, expected[row.Host], packages)
			q.Lock()
			defer q.Unlock()
			if err != nil {
				row.NeedsAdoption = errors.Is(err, sshlink.ErrExisting)
				row.finish("failed", err.Error())
				return
			}
			plans[i] = plan
			r := plan.Request
			row.Arch, row.Task, row.Server = plan.Arch, r.ID, r.Server
			row.From, row.To, row.Digest = r.From.Version, r.To.Version, r.To.Hash[:12]
			if site := r.Site; site != nil {
				row.linkRevision = linkRevision(servers, row.Host, r.Server)
				row.Directory, row.DataDir, row.Listen, row.Rules = site.Dir, site.Data, site.Listen, plan.Rules
				row.Linked, row.Adopted, row.Same = known[r.Server], site.Registered, r.From.Hash == r.To.Hash
				if r.Claim && !row.Linked && job.Pair != "keep" {
					if site.PortConflict {
						row.finish("failed", "回环管理端口 8688 与原有配置冲突。请选择「仅接管，保留授权」，随后在目标机配置可用的回环端口")
						return
					}
					if !site.SupportsPair() {
						row.finish("failed", "原服务已使用非回环管理地址。请选择「仅接管，保留授权」以保留现有监听")
						return
					}
					plan.Request.Pair = job.Pair
					row.Pair = job.Pair
				}
			}
			if r.From.Hash == r.To.Hash && !r.Claim {
				row.finish("unchanged", "")
			} else {
				row.finish("ready", "")
			}
		}(i)
	}
	wg.Wait()
	q.Lock()
	defer q.Unlock()
	anyChange, ok := false, true
	seen := map[string]bool{}
	for i := range job.Items {
		row := &job.Items[i]
		if row.Server != "" && seen[row.Server] {
			row.finish("failed", "重复指向同一台服务器")
		}
		seen[row.Server] = true
		anyChange = anyChange || row.Outcome == "ready"
		ok = ok && row.Error == ""
	}
	job.Done = true
	if !anyChange || !ok {
		return
	}
	approval := &updateApproval{plans: plans, expires: time.Now().Add(15 * time.Minute)}
	q.approval = approval
	job.CanApply = true
	job.Expires = model.Stamp(approval.expires)
	// Release the pinned archive if a preview is left open.
	time.AfterFunc(time.Until(approval.expires), func() {
		q.Lock()
		defer q.Unlock()
		if q.last == job && q.approval != nil {
			q.approval = nil
			job.CanApply = false
		}
	})
}

func (s *Server) applyUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Confirm bool   `json:"confirm"`
		Adopt   bool   `json:"adopt"`
		Pair    string `json:"pair"`
	}
	if readTargetBody(w, r, &in) != nil || !in.Confirm {
		writeErr(w, 400, "请先预览并确认程序更新")
		return
	}
	q := &s.deployments
	q.Lock()
	prev, approval := q.last, q.approval
	if prev == nil || !prev.Preview || !prev.CanApply || !prev.Done || prev.ID != r.PathValue("id") || approval == nil || !time.Now().Before(approval.expires) {
		q.Unlock()
		writeErr(w, 409, "预览已过期、未通过或已执行，请重新检查")
		return
	}
	if in.Adopt != (prev.Action == upgrade.Adopt) || in.Pair != prev.Pair {
		q.Unlock()
		writeErr(w, 400, "请核对接管目录、配对权限和服务重启影响后再确认")
		return
	}
	routes, err := sshlink.Routes(s.Engine.DataDir)
	if err != nil || prev.inventory != routes.Revision {
		q.approval = nil
		prev.CanApply = false
		q.Unlock()
		writeErr(w, 409, "SSH 主机资料或授权已经变化，请重新预览")
		return
	}
	job := copyRollout(prev)
	job.ID, job.Preview, job.CanApply, job.Done, job.Expires = model.NewToken(), false, false, false, ""
	links := s.Engine.Store.Snapshot().Servers
	for i := range job.Items {
		item := &job.Items[i]
		if item.linkRevision != "" && item.linkRevision != linkRevision(links, item.Host, item.Server) {
			q.approval = nil
			prev.CanApply = false
			q.Unlock()
			writeErr(w, 409, "目标机的配对关系已改变，请重新预览")
			return
		}
		if sshlink.Allowed(s.Engine.DataDir, item.Host) != nil {
			q.Unlock()
			writeErr(w, 409, "已授权主机发生变化，请重新检查")
			return
		}
		if item.Outcome == "ready" {
			if i >= len(approval.plans) || approval.plans[i] == nil || approval.plans[i].Request.ID != item.Task || approval.plans[i].Request.Check() != nil {
				q.Unlock()
				writeErr(w, 409, "预览信息不完整，请重新检查")
				return
			}
			item.finish("queued", "")
		}
	}
	before := q.latest
	q.latest = job
	if !q.persist(s.Engine.DataDir) {
		q.latest = before
		q.Unlock()
		writeErr(w, 500, "无法保存升级任务，未执行")
		return
	}
	q.last, q.approval = job, nil
	q.Unlock()
	writeJSON(w, 202, q.snapshot())
	go s.runUpdates(job, approval.plans)
}

func (item *SSHJobItem) finish(state, problem string) {
	item.Outcome, item.Error = state, problem
	item.Stage = map[string]string{
		"pair_failed": "程序已就绪，配对未完成",
		"ready":       "检查通过", "unchanged": "已是相同构建", "queued": "等待执行", "running": "准备传送",
		"succeeded": "自检通过", "failed": "未完成", "rolled_back": "更新失败，已恢复原版本",
		"rollback_failed": "恢复异常，请立即检查", "skipped": "未执行", "unknown": "结果待确认",
	}[state]
}

// Try one changed machine first. Start the next wave only after every
// member in the previous one passed, including the post-start health window.
func waves(indices []int, parallel int, run func(int) bool) []int {
	size := 1
	for len(indices) > 0 {
		n := min(size, len(indices))
		results := make(chan bool, n)
		for _, idx := range indices[:n] {
			go func(i int) { results <- run(i) }(idx)
		}
		indices = indices[n:]
		ok := true
		for i := 0; i < n; i++ {
			if !<-results {
				ok = false
			}
		}
		if !ok {
			return indices
		}
		size = parallel
	}
	return nil
}

func (s *Server) runUpdates(job *SSHJob, plans []*sshlink.UpdatePlan) {
	q, dir := &s.deployments, s.Engine.DataDir
	var indices []int
	for i, row := range job.Items {
		if row.Outcome == "queued" {
			indices = append(indices, i)
		}
	}
	skipped := waves(indices, job.Parallel, func(i int) bool {
		row := &job.Items[i]
		q.Lock()
		if row.linkRevision != "" && row.linkRevision != linkRevision(s.Engine.Store.Snapshot().Servers, row.Host, row.Server) {
			row.finish("skipped", "目标机的配对关系已改变，请重新预览")
			q.persist(dir)
			q.Unlock()
			return false
		}
		row.finish("running", "")
		if job.Warning != "" || !q.persist(dir) {
			row.finish("skipped", "管理端无法保存进度")
			q.Unlock()
			return false
		}
		q.Unlock()
		ctx, cancel := context.WithTimeout(sshlink.PinInventory(context.Background(), job.inventory), 5*time.Minute)
		defer cancel()
		stage := func(name string) { q.Lock(); row.Stage = name; q.Unlock() }
		result := plans[i].Execute(ctx, dir, row.Host, stage)
		success := result.State == "succeeded" || result.State == "unchanged"
		var paired peers.ServerView
		if success && plans[i].Request.Pair != "" {
			stage("原服务已就绪，正在通过 SSH 配对")
			var err error
			paired, err = s.pairAdopted(ctx, plans[i], row.Host)
			if err != nil {
				result.State, result.Problem = "pair_failed", "程序已接管，配对未完成。"+err.Error()+"。核对后可重新接管同版本以配对"
				success = false
			}
		}
		q.Lock()
		row.finish(result.State, result.Problem)
		if plans[i].Request.Claim && (success || result.State == "pair_failed") {
			row.Adopted = true
			if success {
				row.Outcome, row.Stage = "succeeded", "已接管，保留原授权"
				if paired.ID != "" {
					row.SSHMode = paired.SSHMode
					row.Server, row.Linked, row.Stage = paired.ID, true, "已接管并配对"
				}
			}
		}
		saved := q.persist(dir)
		q.Unlock()
		s.logUpdate(job.Action, *row)
		return saved && success
	})
	q.Lock()
	defer q.Unlock()
	for _, i := range skipped {
		job.Items[i].finish("skipped", "前一批未全部通过，已停止后续更新")
	}
	job.Done = true
	q.persist(dir)
}

func (s *Server) logUpdate(action string, row SSHJobItem) {
	op, level := "升级", "info"
	if action == upgrade.Adopt {
		op = "接管"
	}
	if action == upgrade.Rollback {
		op = "回滚"
	}
	if row.Error != "" {
		level = "warn"
	}
	_ = s.Engine.Store.Update(func(st *model.State) error {
		model.AddEvent(st, level, "SSH "+op+" "+row.Host+" · "+row.From+" → "+row.To+" · "+row.Stage)
		return nil
	})
}

func (s *Server) refreshUpdate(w http.ResponseWriter, r *http.Request) {
	q := &s.deployments
	q.Lock()
	job := q.latest
	if job == nil || job.ID != r.PathValue("id") || !job.Done || q.last != nil && !q.last.Done {
		q.Unlock()
		writeErr(w, 409, "没有可刷新的历史任务或已有 SSH 任务进行中")
		return
	}
	var pending []int
	for i, row := range job.Items {
		if row.Outcome == "unknown" {
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 {
		q.Unlock()
		writeErr(w, 409, "没有待确认的升级结果")
		return
	}
	job.Done = false
	q.last, q.approval = job, nil
	q.Unlock()
	writeJSON(w, 202, q.snapshot())
	go func() {
		waves(pending, 3, func(i int) bool {
			row := &job.Items[i]
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			res, err := sshlink.Recover(ctx, s.Engine.DataDir, row.Host, row.Task)
			q.Lock()
			if err != nil {
				row.finish("unknown", err.Error())
			} else if row.Pair != "" && !row.Linked && (res.State == "succeeded" || res.State == "unchanged") {
				row.Adopted = true
				row.finish("pair_failed", "程序已就绪。请先确认服务器列表，必要时重新接管完成配对。查询回执不会重发配对请求")
			} else {
				row.finish(res.State, res.Problem)
			}
			q.persist(s.Engine.DataDir)
			q.Unlock()
			s.logUpdate(job.Action, *row)
			return true
		})
		q.Lock()
		job.Done = true
		q.persist(s.Engine.DataDir)
		q.Unlock()
	}()
}

// An adoption may grant a new link, but must not replace an existing one
// or change the role of any controller already managing the same instance.
func (s *Server) pairAdopted(ctx context.Context, p *sshlink.UpdatePlan, host string) (peers.ServerView, error) {
	code, err := p.Invite(ctx, s.Engine.DataDir, host)
	if err != nil {
		return peers.ServerView{}, err
	}
	id := peers.InvitationServer(code)
	if id == "" || (p.Request.Site.Peer != "" && p.Request.Site.Peer != id) {
		return peers.ServerView{}, errors.New("证书与预检身份不符")
	}
	for _, existing := range s.Engine.Store.Snapshot().Servers {
		if existing.ID == id || existing.SSH == host {
			return peers.ServerView{}, errors.New("配对关系已经改变，原授权保留")
		}
	}
	name := strings.TrimSpace(host)
	if len([]rune(name)) > 64 {
		name = ""
	}
	remote, err := s.Peers.ConnectManagedSSH(ctx, code, name, host)
	if err != nil {
		return peers.ServerView{}, err
	}
	s.fleetCache.invalidate(remote.ID)
	return remote, nil
}
