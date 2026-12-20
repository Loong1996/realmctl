package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"realmctl/internal/paths"
	"realmctl/internal/storage"
	"realmctl/internal/store"
)

// The incoming archive always lands in a fixed root-private location. Copy
// the verified candidate to the program filesystem before the atomic rename.
// A systemd unit may keep its binary and state on different filesystems.
func (t transaction) prepareCandidate(source string, r Request) error {
	if r.Action == Rollback || r.From == r.To {
		return nil
	}
	file := filepath.Join(source, "candidate")
	if info, e := os.Lstat(file); e == nil && info.Mode().IsRegular() && info.Size() == 0 {
		file = filepath.Join(source, "runner")
	}
	raw, err := regular(file, maxProgram)
	if err != nil || Digest(raw) != r.To.Hash {
		return errors.New("传送的升级程序校验失败")
	}
	info, err := os.Lstat(t.program())
	if err != nil || !info.Mode().IsRegular() {
		return errLayout
	}
	out := filepath.Join(t.stage, "candidate")
	if store.WritePrivate(out, raw) != nil || os.Chmod(out, info.Mode().Perm()) != nil {
		return errors.New("无法在原程序目录暂存更新")
	}
	return nil
}

func (x inspection) verify(r Request) error {
	if r.Site == nil || *r.Site != x.view.Site || r.From != x.view.Active || x.view.Site.ID() != r.Server {
		return errChanged
	}
	if r.Action == Rollback {
		if !x.view.Backup.Matches(r.From) || x.view.Backup.Old != r.To {
			return errChanged
		}
	} else if x.view.Interrupted {
		return errors.New("检测到上次切换中断，请先回滚")
	}
	return nil
}

func activateSite(ctx context.Context, upload string, r Request) Result {
	failed := func(err error) Result { return Result{ID: r.ID, State: "failed", Problem: err.Error()} }
	if r.Site == nil || r.Check() != nil {
		return failed(errLayout)
	}
	// Inspect before opening a path from the request. The second check under
	// the installer lock closes the window between review and activation.
	x, err := inspect(ctx, r.Action == Rollback)
	if err != nil {
		return failed(err)
	}
	if err = x.verify(r); err != nil {
		return failed(err)
	}
	root := x.view.Site.Dir
	lock, err := paths.LockProgram(root)
	if err != nil {
		return failed(errBusy)
	}
	defer lock.Close()
	x, err = inspect(ctx, r.Action == Rollback)
	if err != nil {
		return failed(err)
	}
	if err = x.verify(r); err != nil {
		return failed(err)
	}
	info, err := os.Lstat(filepath.Join(upload, "runner"))
	if err != nil {
		return failed(errLayout)
	}
	required := uint64(storage.ReserveBytes)
	if r.Action == Upgrade && r.To != r.From {
		if c, e := os.Lstat(filepath.Join(upload, "candidate")); e == nil && c.Size() > 0 {
			info = c
		}
		required += uint64(info.Size()) + x.view.ConfigBytes + (1 << 20)
	}
	if x.view.Free < required {
		return failed(errSpace)
	}
	l := x.view.Site.location()
	t := transaction{root: root, version: programVersion, healthy: l.healthy, restart: l.restart, snapshot: &x}
	base := t.path(".")
	made := absent(base)
	if made {
		if err = os.Mkdir(base, 0700); err != nil {
			return failed(errHistory)
		}
		defer os.Remove(base) // only succeeds if our new folder is still empty
	}
	if !privateRoot(base) {
		return failed(errHistory)
	}
	t.stage, err = os.MkdirTemp(base, ".switch-")
	if err != nil {
		return failed(errHistory)
	}
	defer cleanStage(t.stage)
	if err = t.prepareCandidate(upload, r); err != nil {
		return failed(err)
	}
	// Persist the exact service binding before the first possible rename.
	// A power loss must still leave an addressable rollback path.
	record := registration{Site: x.view.Site, Task: r.ID, Pair: r.Pair, Build: r.To}
	raw, _ := json.Marshal(record)
	if store.WritePrivate(siteFile(SitePending), raw) != nil {
		return failed(errBinding)
	}
	result := t.execute(ctx, r)
	switch result.State {
	case "succeeded", "unchanged":
		if os.Rename(siteFile(SitePending), siteFile(SiteRecord)) != nil {
			return failed(errors.New("程序已就绪，接管记录未能提交，请检查目标机磁盘并重新预览"))
		}
	case "failed", "rolled_back":
		if !x.view.Interrupted {
			_ = os.Remove(siteFile(SitePending))
		}
	}
	return result
}

// PairSource is only used by the local, verified post-upgrade executable.
// Never print an invitation to journald or put it in a job receipt.
func PairSource(id string) (string, string, string, error) {
	if !ValidID(id) || os.Geteuid() != 0 || !absent(siteFile(SitePending)) || !trustedDirectory(SiteBase) {
		return "", "", "", errBinding
	}
	reg, known, e := registered()
	if e != nil || !known || reg.Task != id || (reg.Pair != "read" && reg.Pair != "manage") || !reg.Site.SupportsPair() {
		return "", "", "", errBinding
	}
	raw, e := regular(siteFile(id+".json"), 4096)
	var result Result
	if e != nil || json.Unmarshal(raw, &result) != nil || !result.Valid(id) || (result.State != "succeeded" && result.State != "unchanged") {
		return "", "", "", errBinding
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	x, e := inspect(ctx, false)
	if e != nil || x.view.Active != reg.Build || x.view.Site.Listen != reg.Site.Listen {
		return "", "", "", errChanged
	}
	return reg.Site.Data, reg.Pair, reg.Site.Listen, nil
}
