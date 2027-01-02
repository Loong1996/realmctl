package control

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/Loong1996/HopAxis/v2/internal/updatecenter"
)

func (s *Server) managedProgress(r *http.Request) (any, error) {
	if !s.primaryAdmin(r) {
		return nil, problem(403, "仅限主管理员操作")
	}
	return updatecenter.DatabaseProgress(s.options.UpdateBridge, r.URL.Query().Get("id")), nil
}
func (s *Server) managedDatabase(r *http.Request) (any, error) {
	var q struct {
		Driver string `json:"driver"`
	}
	if e := decode(r, &q); e != nil {
		return nil, e
	}
	if e := s.requireRecent(r); e != nil {
		return nil, e
	}
	if !s.canManageDatabase() || q.Driver != "mysql" && q.Driver != "postgres" {
		return nil, problem(409, "请使用已接入宿主监管服务的一键 Docker 面板")
	}
	d := &s.database
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closing || d.busy || d.uploading {
		return nil, problem(409, "主库任务正在进行")
	}
	if _, err := persist.ManagedPrimary(s.options.DataDir, q.Driver, true); err != nil {
		return nil, problem(409, "请检查托管数据库的私有目录和凭据文件")
	}
	if err := audit(s.db, "admin", "database_prepare", q.Driver); err != nil {
		return nil, err
	}
	result, err := updatecenter.Provision(s.options.UpdateBridge, q.Driver)
	if err != nil {
		return nil, problem(409, "宿主机正在处理其他请求，请稍后重试")
	}
	return result, nil
}
func (s *Server) canManageDatabase() bool {
	if s.options.HAEnabled() || s.options.DataDir != "/data" && filepath.Dir(s.options.DataDir) != "/data/installations" || s.options.UpdateBridge == "" {
		return false
	}
	_, ok := updatecenter.CanProvision(s.options.UpdateBridge)
	return ok
}
func (s *Server) storageInfo(result map[string]any, p persist.PrimaryProfile) {
	dir := s.options.DataDir
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	managed := s.canManageDatabase()
	result["managed_available"] = managed
	result["data_dir"] = dir
	if managed {
		result["data_volume"] = "hopaxis-panel-data"
	}
	if path := updatecenter.ManagedDatabaseDir(p.Driver); path != "" && p.Name == "web:hopaxis_managed."+p.Driver {
		result["db_volume"] = "hopaxis-panel-" + p.Driver
		result["db_path"] = path
	}
	if p.Driver == "sqlite" {
		result["db_path"] = filepath.Join(dir, "controller.db")
		var n int64
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if fi, e := os.Stat(filepath.Join(dir, "controller.db"+suffix)); e == nil {
				n += fi.Size()
			}
		}
		result["database_bytes"] = n
	} else if s.db.External() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if n, err := s.db.ExternalBytes(ctx); err == nil {
			result["database_bytes"] = n
		}
	}
	var last time.Time
	entries, _ := os.ReadDir(filepath.Join(dir, "database-history"))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, e := os.Lstat(filepath.Join(dir, "database-history", entry.Name(), "receipt.json")); e != nil {
			continue
		}
		if fi, e := os.Lstat(filepath.Join(dir, "database-history", entry.Name(), "source.age")); e == nil && fi.Mode().IsRegular() && fi.ModTime().After(last) {
			last = fi.ModTime()
		}
	}
	if !last.IsZero() {
		result["last_backup"] = last
	}
}
