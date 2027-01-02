package control

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/Loong1996/HopAxis/v2/internal/updatecenter"
)

func (d *databaseRuntime) setJob(job databaseJob) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.job = job
}

func (s *Server) runDatabaseJob(tk databaseTicket, j databaseJob, pass string) {
	d := &s.database
	if tk.file != "" {
		defer os.Remove(tk.file)
	}
	// Waiting here (not in the request handler) lets the approval HTTP request
	// release its read lease. Shutdown joins this task before closing the store.
	s.handoff.gate.Lock()
	defer s.handoff.gate.Unlock()
	restart, err := s.databaseWindow(tk, &j, pass)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.busy = false
	switch {
	case restart:
		// An ambiguous retirement is resolved on Open under the directory lock.
		// This handler must never resume writing after a durable switch intent.
		s.handoff.stopped = true
		j.Phase = "restarting"
		if err != nil {
			j.Message = "正在核对切换记录，若启动受阻请保留现场并检查主库连接"
		}
		close(d.restart)
	case err != nil:
		j.Phase = "failed"
		var issue *fail
		if errors.As(err, &issue) {
			j.Message = issue.msg
		} else {
			j.Message = persist.PrimaryIssue(err).Advice
		}
		if !s.handoff.stopped && !s.updates.draining {
			_ = audit(s.db, "admin", "database_failed", j.ID)
		}
	default:
		j.Phase = "ready"
	}
	d.job = j
}

func (s *Server) databaseWindow(tk databaseTicket, j *databaseJob, pass string) (restart bool, err error) {
	if s.handoff.stopped || s.updates.draining || checkHandoff(s.options.DataDir) != nil {
		return false, problem(409, "控制器正在更新或交接")
	}
	if s.options.UpdateBridge != "" {
		if status, e := updatecenter.Read(s.options.UpdateBridge, updatecenter.Controller); e == nil && status.Fresh(time.Now()) && status.Phase != updatecenter.Idle {
			return false, problem(409, "版本更新尚未结束，请稍后操作")
		}
	}
	s.mu.Lock()
	valid := time.Now().Before(s.sessions[tk.session])
	s.mu.Unlock()
	if !valid || !time.Now().Before(tk.expires) {
		return false, problem(409, "主管理员会话或批准已过期")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	dir := s.options.DataDir
	if !isExport(tk.action) {
		if tk.profilesRevision != s.setting("db-profiles").Revision {
			return false, problem(409, "备用连接已更新，请重新测试目标库")
		}
		p, sum, e := persist.CheckPrimary(ctx, dir, tk.target, primarySchema(), s.databaseProfiles()...)
		if e != nil {
			return false, e
		}
		if p.Driver != tk.driver || sum != tk.digest {
			return false, problem(409, "目标连接已变化，请重新测试")
		}
	}
	if tk.action == "restore" {
		j.Phase = "authenticating"
		s.database.setJob(*j)
		if err = s.authenticateArchive(tk.file, pass, tk.backup); err != nil {
			return false, err
		}
	}
	base := filepath.Join(dir, "database-history")
	if err = os.MkdirAll(base, 0700); err != nil {
		return false, err
	}
	if fi, e := os.Lstat(base); e != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return false, problem(409, "database-history 须为 0700 私有目录")
	}
	stage := filepath.Join(base, j.ID)
	if err = os.Mkdir(stage, 0700); err != nil {
		return false, err
	}
	key := pass
	if !isExport(tk.action) {
		if key, err = updateBackupKey(dir); err != nil {
			return false, problem(409, "请检查私有 update-backup.key 及数据目录权限")
		}
	}
	// DNS refreshes may need one last gate read to finish after cancellation.
	// Fence ordinary requests before letting those workers drain.
	s.handoff.stopped = true
	s.drainFencedWorkers()
	s.handoff.stopped = false
	defer func() {
		if !restart {
			s.startWorkers()
		}
	}()
	if err = s.readyToUpdate(s.db, tk.revision); err != nil {
		return false, err
	}
	// The encrypted snapshot and readback each have a large, short-lived
	// scrypt working set. Release it before opening a second database.
	debug.FreeOSMemory()
	defer debug.FreeOSMemory()
	j.Phase = "backing_up"
	s.database.setJob(*j)
	source, err := os.OpenFile(filepath.Join(stage, "source.age"), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return false, err
	}
	defer source.Close()
	if err = s.writeArchive(ctx, source, key, tk); err != nil {
		return false, err
	}
	debug.FreeOSMemory()
	if j.SHA256, err = archiveChecksum(source); err != nil {
		return false, err
	}
	if err = syncDirectory(stage); err != nil {
		return false, err
	}
	if err = syncDirectory(base); err != nil {
		return false, err
	}
	if err = syncDirectory(dir); err != nil {
		return false, err
	}
	if isExport(tk.action) {
		info, e := source.Stat()
		if e != nil || info.Size() > databaseArchiveLimit {
			return false, problem(422, "加密文件超过 2 GiB，请分开导出审计归档或使用离线迁移")
		}
		return false, savePrimaryReceipt(stage, *j)
	}

	if tk.action == "restore" || tk.action == "import" {
		source, err = os.Open(tk.file)
		if err != nil {
			return false, err
		}
		defer source.Close()
		actual, e := archiveChecksum(source)
		if e != nil || actual != tk.backup {
			return false, problem(409, "暂存快照已改变，未执行恢复")
		}
		key = pass
	}
	var info externalIdentity
	var src io.Reader
	var site siteArchive
	if tk.action == "import" {
		site, src, err = s.prepareSite(tk, source, key, stage)
		info = site.externalIdentity
	} else {
		info, src, err = s.openDatabaseArchive(source, key)
	}
	if err != nil {
		return false, err
	}
	if tk.action == "copy" && info.Revision != tk.revision {
		return false, problem(409, "源版本发生变化，请重新核对")
	}
	j.Phase = "preparing"
	s.database.setJob(*j)
	target, err := persist.OpenPrimaryTarget(ctx, dir, stage, tk.target, tk.digest, primarySchema(), s.databaseProfiles()...)
	if err != nil {
		return false, err
	}
	defer target.Close()
	j.Phase = "copying"
	s.database.setJob(*j)
	err = target.Restore(ctx, src, func(db persist.DB) error {
		if tk.action == "import" {
			if e := s.validateSite(db, site, stage, j.ID); e != nil {
				return e
			}
		} else if err := s.verifyPrimary(db, info); err != nil {
			return err
		}
		if tk.action == "restore" {
			// Keep the current administrator, renewed TLS leaf and latest consumed
			// factors. A previously used one-time recovery code must stay invalid.
			factor, err := readAdminFactor(s.db)
			if err != nil {
				return err
			}
			if err = persist.Save(db, "auth", s.auth); err != nil {
				return err
			}
			if err = persist.Save(db, adminFactorKey, factor); err != nil {
				return err
			}
			if err = retainAPIKeys(s.db, db); err != nil {
				return err
			}
		}
		if tk.action == "restore" || tk.action == "import" {
			// Session cookies can have been invalidated after the backup. Only
			// a live copy to another database should carry over active logins.
			if _, err := db.Exec("DELETE FROM commerce_sessions"); err != nil {
				return err
			}
		}
		return audit(db, "admin", "database_activated", j.ID+" / "+j.Driver)
	}, func(i, total int, rows int64) {
		j.Tables, j.Total = i, total
		j.Rows += rows
		s.database.setJob(*j)
	})
	if err != nil {
		return false, err
	}
	j.Phase = "verified"
	s.database.setJob(*j)
	if err = savePrimaryReceipt(stage, *j); err != nil {
		return false, err
	}
	var ports updateIntent
	if tk.action == "import" {
		if !s.emptyInstallation() {
			return false, problem(409, "本机数据已变化，已停止迁移")
		}
		if ports, err = s.stageSitePorts(site); err != nil {
			return false, err
		}
	}
	restart, err = s.db.CommitPrimary(ctx, target, j.ID)
	// First-run copy preserves only the initiating live session, and only
	// across this exact in-process reopen with the same controller key.
	if restart && err == nil && tk.action == "copy" && tk.panel != nil && s.startup.Required {
		s.mu.Lock()
		login := &tk.panel.host.setupLogin
		login.session, login.pin, login.job = tk.session, s.fingerprint, j.ID
		login.expiry, login.verified = s.sessions[tk.session], s.verified[tk.session]
		s.mu.Unlock()
	}
	if ports.Ticket != "" {
		if !restart {
			os.Remove(s.stageFile())
		} else if err == nil {
			tk.panel.host.setupPorts = ports
		}
	}
	return restart, err
}

// During a same-site restore the fenced, current primary is authoritative
// for API access. The target is still staged and cannot be activated if
// any row fails to copy. A fresh site import has no such source of truth.
func retainAPIKeys(current, target persist.DB) error {
	rows, err := current.Query("SELECT id,digest,body FROM api_keys ORDER BY rowid")
	if err != nil {
		return err
	}
	defer rows.Close()
	if _, err := target.Exec("DELETE FROM api_keys"); err != nil {
		return err
	}
	for rows.Next() {
		var id, digest string
		var body []byte
		if err := rows.Scan(&id, &digest, &body); err != nil {
			return err
		}
		if _, err := target.Exec("INSERT INTO api_keys VALUES(?,?,?)", id, digest, body); err != nil {
			return err
		}
	}
	return rows.Err()
}

func archiveChecksum(f *os.File) (string, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (s *Server) openDatabaseArchive(f *os.File, pass string) (externalIdentity, io.Reader, error) {
	var info externalIdentity
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return info, nil, err
	}
	plain, err := decryptExternal(f, pass)
	if err != nil {
		return info, nil, problem(422, "备份口令错误或加密快照损坏")
	}
	dec := json.NewDecoder(plain)
	dec.DisallowUnknownFields()
	if err = dec.Decode(&info); err != nil || info.Fingerprint != s.fingerprint || info.Revision < 0 || info.CustomTLS != (s.options.CertFile != "") {
		return info, nil, problem(422, "请使用本控制器相同身份和证书的主库加密快照")
	}
	return info, io.MultiReader(dec.Buffered(), plain), nil
}

func (s *Server) authenticateArchive(file, pass, sum string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	actual, err := archiveChecksum(f)
	if err != nil || actual != sum {
		return problem(422, "可信密文摘要不符")
	}
	_, src, err := s.openDatabaseArchive(f, pass)
	if err != nil {
		return err
	}
	if _, err = io.Copy(io.Discard, src); err != nil {
		return problem(422, "加密快照截断或认证失败")
	}
	return nil
}

func (s *Server) verifyPrimary(db persist.DB, info externalIdentity) error {
	c, err := externalCredentials(db)
	if err != nil || c.Root != s.auth.Root || c.Server.Key != s.auth.Server.Key {
		return problem(409, "主库快照与当前控制器身份不一致")
	}
	if _, err = readAdminFactor(db); err != nil {
		return err
	}
	if _, err = loadSite(db); err != nil {
		return err
	}
	cfg := new(appRegistry)
	if err = cfg.load(db); err != nil {
		return err
	}
	return s.readyToUpdate(db, info.Revision)
}

func savePrimaryReceipt(stage string, j databaseJob) error {
	f, err := os.OpenFile(filepath.Join(stage, "receipt.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(j)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return syncDirectory(stage)
}

func (s *Server) databaseReceipt(job string) *databaseJob {
	var j databaseJob
	raw, err := os.ReadFile(filepath.Join(s.options.DataDir, "database-history", job, "receipt.json"))
	if err != nil || json.Unmarshal(raw, &j) != nil || j.ID != job {
		return nil
	}
	j.Phase = "active"
	return &j
}
