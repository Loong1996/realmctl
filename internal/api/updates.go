package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"realmctl/internal/install"
	"realmctl/internal/model"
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
	if err != nil || json.Unmarshal(raw, &job) != nil || !upgrade.ValidID(job.ID) || job.Preview || len(job.Items) == 0 || len(job.Items) > 64 || job.Action != upgrade.Upgrade && job.Action != upgrade.Rollback {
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
		Revision string   `json:"revision"`
		Action   string   `json:"action"`
		Version  string   `json:"version"`
		Parallel int      `json:"parallel"`
	}
	if readTargetBody(w, r, &in) != nil || len(in.Hosts) < 1 || len(in.Hosts) > 64 || in.Action != upgrade.Upgrade && in.Action != upgrade.Rollback {
		writeErr(w, 400, "请选择升级或回滚，以及 1 到 64 台 SSH 主机")
		return
	}
	if in.Version == "" {
		in.Version = "current"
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
	job := &SSHJob{inventory: routes.Revision, ID: model.NewToken(), Action: in.Action, Version: in.Version, Preview: true, Parallel: in.Parallel}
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

func (s *Server) planUpdates(job *SSHJob) {
	q := &s.deployments
	packages := &install.FleetPackages{Dir: s.Engine.ExeDir, Version: job.Version}
	plans := make([]*sshlink.UpdatePlan, len(job.Items))
	expected := map[string]string{}
	for _, linked := range s.Engine.Store.Snapshot().Servers {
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
			q.Unlock()
			plan, err := sshlink.PlanUpdate(ctx, s.Engine.DataDir, row.Host, job.Action, expected[row.Host], packages)
			q.Lock()
			defer q.Unlock()
			if err != nil {
				row.finish("failed", err.Error())
				return
			}
			plans[i] = plan
			r := plan.Request
			row.Arch, row.Task, row.Server = plan.Arch, r.ID, r.Server
			row.From, row.To, row.Digest = r.From.Version, r.To.Version, r.To.Hash[:12]
			if r.From.Hash == r.To.Hash {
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
		Confirm bool `json:"confirm"`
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
	for i := range job.Items {
		item := &job.Items[i]
		if sshlink.Allowed(s.Engine.DataDir, item.Host) != nil {
			q.Unlock()
			writeErr(w, 409, "已授权主机发生变化，请重新检查")
			return
		}
		if item.Outcome == "ready" {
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
		"ready": "检查通过", "unchanged": "已是相同构建", "queued": "等待执行", "running": "准备传送",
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
		row.finish("running", "")
		if job.Warning != "" || !q.persist(dir) {
			row.finish("skipped", "管理端无法保存进度")
			q.Unlock()
			return false
		}
		q.Unlock()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		result := plans[i].Execute(ctx, dir, row.Host, func(stage string) { q.Lock(); row.Stage = stage; q.Unlock() })
		q.Lock()
		row.finish(result.State, result.Problem)
		saved := q.persist(dir)
		q.Unlock()
		s.logUpdate(job.Action, *row)
		return saved && (result.State == "succeeded" || result.State == "unchanged")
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
