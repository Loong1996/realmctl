package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"realmctl/internal/paths"
	"realmctl/internal/storage"
	"realmctl/internal/store"
)

// RunWorker is invoked by systemd from a freshly transferred, verified
// directory. It accepts neither arbitrary paths nor service names.
func RunWorker() error {
	refused := errors.New("仅限受管的临时升级服务使用")
	exe, err := os.Executable()
	if err != nil || os.Geteuid() != 0 || filepath.Base(exe) != "runner" {
		return refused
	}
	stage := filepath.Dir(exe)
	base := filepath.Dir(stage)
	id := filepath.Base(stage)
	legacy := base == filepath.Join(managedRoot, privateDir) && privateRoot(managedRoot)
	if !ValidID(id) || (!legacy && (base != SiteBase || !trustedDirectory(base))) || !privateRoot(base) || !privateRoot(stage) {
		return refused
	}
	real, err := filepath.EvalSymlinks(exe)
	if err != nil || real != exe {
		return refused
	}
	defer cleanStage(stage)
	done := filepath.Join(base, id+".json")
	if _, err = os.Lstat(done); !os.IsNotExist(err) {
		return refused
	}
	write := func(r Result) error {
		data, _ := json.Marshal(r)
		return store.WritePrivate(done, data)
	}
	fail := func(msg string) error { return write(Result{ID: id, State: "failed", Problem: msg}) }
	lock, err := paths.Lock(base)
	if err != nil {
		return fail("目标机已有升级任务或升级目录不可写")
	}
	defer lock.Close()
	pruneResults(base)
	var r Request
	data, err := regular(filepath.Join(stage, "request.json"), 32<<10)
	if err != nil || json.Unmarshal(data, &r) != nil || r.ID != id || r.Check() != nil {
		return fail("升级请求不完整")
	}
	if (r.Site != nil) != (base == SiteBase) {
		return fail("升级通道和服务类型不一致")
	}
	if bytes, ok := storage.Free(base); !ok || bytes < storage.ReserveBytes {
		return fail("目标机磁盘剩余空间不足 64 MiB")
	}
	if r.Site != nil {
		ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
		defer stop()
		ctx, cancel := context.WithTimeout(ctx, 115*time.Second)
		defer cancel()
		return write(activateSite(ctx, stage, r))
	}
	marker, err := os.Lstat(filepath.Join(managedRoot, ".ssh-managed"))
	if err != nil || !marker.Mode().IsRegular() || ServerID(filepath.Join(managedRoot, "data")) != r.Server {
		return fail("目标服务器身份或安装标记已变化")
	}
	dirLock, e := paths.LockProgram(managedRoot)
	if e != nil {
		return fail(errBusy.Error())
	}
	defer dirLock.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 95*time.Second)
	defer cancel()
	if property(ctx, "WorkingDirectory") != managedRoot {
		return fail("服务工作目录不符合 SSH 托管安装")
	}
	t := transaction{root: managedRoot, stage: stage, version: programVersion, healthy: originalLocation.healthy, restart: originalLocation.restart}
	return write(t.execute(ctx, r))
}

func cleanStage(stage string) {
	for _, name := range []string{"runner", "candidate", "request.json", "id", "SHA256SUMS", "next", "restore"} {
		_ = os.Remove(filepath.Join(stage, name))
	}
	_ = os.Remove(stage)
}

func pruneResults(base string) {
	entries, _ := os.ReadDir(base)
	var results []os.FileInfo
	for _, entry := range entries {
		// A power loss or SIGKILL can prevent deferred cleanup. Touch
		// only old, private staging directories and known payload names.
		if entry.IsDir() && ValidID(entry.Name()) {
			stage := filepath.Join(base, entry.Name())
			if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > time.Hour && privateRoot(stage) {
				cleanStage(stage)
			}
		}
		id, ok := strings.CutSuffix(entry.Name(), ".json")
		if ok && ValidID(id) && entry.Type().IsRegular() {
			if info, err := entry.Info(); err == nil {
				results = append(results, info)
			}
		}
	}
	sort.Slice(results, func(i, j int) bool { return results[i].ModTime().After(results[j].ModTime()) })
	for _, info := range results[min(7, len(results)):] {
		_ = os.Remove(filepath.Join(base, info.Name()))
	}
}
