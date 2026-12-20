package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"realmctl/internal/store"
)

const (
	privateDir = ".upgrades"
	previous   = "previous.json"
	pending    = "pending.json"
	maxProgram = 40 << 20
)

type transaction struct {
	root, stage string
	snapshot    *inspection
	version     func(context.Context, string) (string, error)
	healthy     func(context.Context, string) error
	restart     func(context.Context, string) error
}

func (t transaction) path(name string) string { return filepath.Join(t.root, privateDir, name) }
func (t transaction) program() string         { return filepath.Join(t.root, "realmctl") }
func (t transaction) saved(i Image) string    { return t.path("image-" + i.Hash) }

func regular(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > limit {
		return nil, errors.New("文件无效")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(b)) != info.Size() {
		return nil, errors.New("文件已变化")
	}
	return b, nil
}
func matches(path string, img Image) bool {
	raw, err := regular(path, maxProgram)
	return err == nil && img.Valid() && Digest(raw) == img.Hash
}
func (t transaction) backup(name string) Backup {
	var b Backup
	data, err := regular(t.path(name), 2048)
	if err == nil && json.Unmarshal(data, &b) == nil && b.Matches(b.New) {
		return b
	}
	return Backup{}
}

// Only garbage-collect files created by this protocol. Retain the last
// successful backup even when a subsequent upgrade failed and was reverted.
func (t transaction) prune() {
	keep := t.backup(previous).Old.Hash
	busy := t.backup(pending).Old.Hash
	entries, _ := os.ReadDir(t.path("."))
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}
		var hash string
		switch {
		case strings.HasPrefix(name, "image-"):
			hash = strings.TrimPrefix(name, "image-")
		case t.snapshot != nil && strings.HasPrefix(name, "config-") && strings.HasSuffix(name, ".json"):
			hash = strings.TrimSuffix(strings.TrimPrefix(name, "config-"), ".json")
		case t.snapshot != nil && strings.HasPrefix(name, "unit-") && strings.HasSuffix(name, ".service"):
			hash = strings.TrimSuffix(strings.TrimPrefix(name, "unit-"), ".service")
		}
		if ValidHash(hash) && hash != keep && hash != busy {
			_ = os.Remove(t.path(name))
		}
	}
}

func (t transaction) save(r Request) error {
	old := t.saved(r.From)
	if err := os.Link(t.program(), old); err != nil && !os.IsExist(err) {
		return err
	}
	if !matches(old, r.From) {
		return errors.New("旧程序校验失败")
	}
	// Retain the exact pre-switch state for manual recovery. Program rollback
	// never restores an old traffic ledger, credential or forwarding rule.
	if t.snapshot != nil {
		if len(t.snapshot.config) == 0 || len(t.snapshot.unit) == 0 ||
			store.WritePrivate(t.path("config-"+r.From.Hash+".json"), t.snapshot.config) != nil ||
			store.WritePrivate(t.path("unit-"+r.From.Hash+".service"), t.snapshot.unit) != nil {
			return errors.New("无法备份现有配置及服务单元")
		}
	}
	data, _ := json.Marshal(Backup{Old: r.From, New: r.To})
	return store.WritePrivate(t.path(pending), data)
}

// Link into the staging directory first. Rename keeps the installed path
// present throughout the switch, including while the old service exits.
func (t transaction) swap(source string, img Image) error {
	next := filepath.Join(t.stage, "next")
	if err := os.Link(source, next); err != nil {
		return err
	}
	defer os.Remove(next)
	if !matches(next, img) {
		return errors.New("程序不匹配")
	}
	f, err := os.Open(next)
	if err != nil {
		return err
	}
	err = f.Sync()
	_ = f.Close()
	if err != nil {
		return err
	}
	if err = os.Rename(next, t.program()); err != nil {
		return err
	}
	if dir, e := os.Open(t.root); e == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}
	return nil
}

func (t transaction) execute(ctx context.Context, r Request) Result {
	result := func(state, problem string) Result { return Result{ID: r.ID, State: state, Problem: problem} }
	fail := func(msg string) Result { return result("failed", msg) }
	if err := r.Check(); err != nil {
		return fail(err.Error())
	}
	if !matches(t.program(), r.From) {
		return fail("在用程序已变化，请重新检查")
	}
	if r.From.Hash == r.To.Hash {
		return result("unchanged", "")
	}
	defer t.prune()
	interrupted := t.backup(pending)
	var src string
	if r.Action == Rollback {
		backup := t.backup(previous)
		if interrupted.Matches(r.From) {
			backup = interrupted
		}
		if !backup.Matches(r.From) || backup.Old != r.To {
			return fail("回滚快照与当前程序不匹配")
		}
		src = t.saved(r.To)
	} else {
		if interrupted.Matches(r.From) {
			return fail("上次更新中断，请先回滚并确认运行状态")
		}
		src = filepath.Join(t.stage, "candidate")
		if info, err := os.Lstat(src); err == nil && info.Mode().IsRegular() && info.Size() == 0 {
			src = filepath.Join(t.stage, "runner")
		}
	}
	if !matches(src, r.To) {
		return fail("目标程序或快照校验失败")
	}
	v, err := t.version(ctx, src)
	if err != nil || v != r.To.Version {
		return fail("目标程序的版本或架构不符")
	}
	// A broken service may need explicit recovery. Only a normal upgrade
	// requires the current service to pass all checks before switching.
	if r.Action == Upgrade {
		if err = t.healthy(ctx, r.From.Version); err != nil {
			return fail("原服务自检未通过，已保留原程序。" + err.Error())
		}
	}
	if ctx.Err() != nil || !matches(t.program(), r.From) {
		return fail("原程序已改变或检查超时")
	}
	// On rollback, keep a temporary link to the current build but do not
	// replace the recovery manifest with a known-bad candidate.
	restore := filepath.Join(t.stage, "restore")
	if err = os.Link(t.program(), restore); err != nil {
		return fail("无法暂存原程序")
	}
	if r.Action == Upgrade {
		if err = t.save(r); err != nil {
			return fail("无法创建回滚快照")
		}
	}
	if err = t.swap(src, r.To); err != nil {
		if r.Action == Upgrade {
			_ = os.Remove(t.path(pending))
		}
		return fail("无法替换程序，原文件已保留")
	}
	err = t.restart(ctx, r.To.Version)
	if err == nil && r.Action == Upgrade {
		if os.Rename(t.path(pending), t.path(previous)) != nil {
			err = errors.New("回滚记录未能保存")
		}
	}
	if err == nil {
		if r.Action == Rollback {
			// An interrupted install may have its own previous backup.
			if interrupted.Matches(r.From) {
				_ = os.Remove(t.path(pending))
			} else {
				_ = os.Remove(t.path(previous))
			}
		}
		return result("succeeded", "")
	}

	// Do not inherit a failed activation's timeout or cancellation.
	recoverCtx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	if !matches(t.program(), r.To) || t.swap(restore, r.From) != nil {
		return result("rollback_failed", "新程序异常，无法安全还原，请在目标机检查程序和快照")
	}
	if t.restart(recoverCtx, r.From.Version) != nil {
		return result("rollback_failed", "已还原原程序，服务自检仍未通过，请检查目标机日志")
	}
	if r.Action == Upgrade {
		_ = os.Remove(t.path(pending))
	}
	return result("rolled_back", err.Error())
}
