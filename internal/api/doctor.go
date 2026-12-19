package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/platform"
	"realmctl/internal/storage"
)

type packageJob struct {
	Running bool   `json:"running"`
	Error   string `json:"error,omitempty"`
	At      string `json:"at,omitempty"`
}
type packageQueue struct {
	sync.Mutex
	job packageJob
}

func (q *packageQueue) snapshot() packageJob {
	q.Lock()
	defer q.Unlock()
	return q.job
}

// Mounted on the local control socket only. Remote controllers, API grants
// and delegated administrators cannot use the daemon's package manager.
func (s *Server) doctor(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可以执行系统自检和依赖安装")
		return
	}
	q := &s.packages
	if r.Method == http.MethodGet && r.URL.Path == "/api/doctor/job" {
		writeJSON(w, 200, q.snapshot())
		return
	}
	var in struct {
		Confirm bool   `json:"confirm"`
		Plan    string `json:"plan"`
	}
	if r.Method == http.MethodPost {
		if readTargetBody(w, r, &in) != nil || !in.Confirm || in.Plan == "" {
			writeErr(w, 400, "请先检查并确认本机依赖清单")
			return
		}
	}
	st := s.Engine.Store.Snapshot()
	dir := s.Engine.ExeDir
	report := platform.Inspect(r.Context(), dir, st)
	if r.Method != http.MethodPost {
		disk := storage.Inspect(s.Engine.DataDir)
		disk.Warning = s.storageWarning()
		writeJSON(w, 200, map[string]any{"system": report, "job": q.snapshot(), "storage": disk})
		return
	}
	if report.Plan != in.Plan {
		writeErr(w, 409, platform.ErrChanged.Error())
		return
	}
	if !report.CanInstall {
		writeErr(w, 403, "自动安装需要本机 root 权限和受支持的包管理器")
		return
	}
	q.Lock()
	if q.job.Running {
		q.Unlock()
		writeErr(w, 409, "已有依赖安装任务在进行")
		return
	}
	job := packageJob{Running: true, At: model.Stamp(time.Now())}
	q.job = job
	q.Unlock()
	writeJSON(w, http.StatusAccepted, job)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		err := platform.Install(ctx, dir, st, report.Plan, io.Discard)
		level, msg := "info", "依赖安装完成"
		if err != nil {
			level, msg = "error", "依赖安装失败"
			job.Error = err.Error()
		}
		_ = s.Engine.Store.Update(func(st *model.State) error {
			model.AddEvent(st, level, msg+" · "+strings.Join(report.Packages, "、"))
			return nil
		})
		q.Lock()
		job.Running = false
		q.job = job
		q.Unlock()
	}()
}

func (s *Server) storageWarning() string {
	free, ok := storage.Free(s.Engine.DataDir)
	failed := false
	if runner, has := s.Engine.Runner.(interface{ LogFailed() bool }); has {
		failed = runner.LogFailed()
	}
	return storage.Warning(free, ok, failed)
}
