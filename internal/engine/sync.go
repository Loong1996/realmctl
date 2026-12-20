package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"realmctl/internal/firewall"
	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/paths"
	"realmctl/internal/render"
	"realmctl/internal/supervise"
)

func (e *Engine) Sync(ctx context.Context) Result {
	pre := e.Store.Snapshot()
	looked := lookupAll(ctx, domainHosts(pre), pre.Settings.Nameservers, e.Lookup)

	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return Result{}
	}

	now := time.Now()

	_ = e.Store.Update(func(st *model.State) error {
		for i := range st.Allows {
			item := &st.Allows[i]
			if item.Kind != "domain" || !item.Enabled {
				continue
			}
			res, ok := looked[item.Value]
			if !ok {
				continue
			}
			if res.err != nil {
				msg := res.err.Error()
				prevErr := item.ResolveError
				item.ResolveError = msg
				if prevErr != msg {
					if len(item.Resolved) > 0 {
						model.AddEvent(st, "warn", fmt.Sprintf("域名 %s 解析失败：%s。保留上次解析的地址", item.Value, msg))
					} else {
						model.AddEvent(st, "warn", fmt.Sprintf("域名 %s 解析失败：%s", item.Value, msg))
					}
				}
				continue
			}
			ips := canonical(res.ips)
			if !same(ips, canonical(item.Resolved)) {
				shown := "没有地址"
				if len(ips) > 0 {
					shown = strings.Join(ips, ", ")
				}
				model.AddEvent(st, "info", fmt.Sprintf("域名 %s 解析到 %s", item.Value, shown))
				item.Resolved = ips
			}
			item.ResolveError = ""
			item.ResolvedAt = model.Stamp(now)
		}
		st.LastResolve = model.Stamp(now)
		return nil
	})

	return e.applyCurrentLocked(ctx)
}

// A quota transition reuses the last resolved source allowlist. Waiting for
// a full DNS refresh here can leave an over-limit listener running for minutes.
func (e *Engine) applyCurrentLocked(ctx context.Context) Result {
	st := e.Store.Snapshot()
	configured := st.Rules
	mode := e.reloadMode(st)
	var next map[string]bool
	if e.Traffic != nil {
		view := e.Traffic.Prepare(ctx, st, e.status.processes()...)
		next = pausedRules(view)
		st = meter.Effective(st, view)
	}
	if ctx.Err() != nil {
		return Result{}
	}
	tomlText := render.Toml(st, "stdout")
	tomlPath := filepath.Join(e.DataDir, "realm.toml")
	bin := paths.ResolveRealm(e.ExeDir, st.Settings.RealmBin)
	_, binErr := os.Stat(bin)
	desiredSig := shortHash(mode + "\n" + bin + "\n" + tomlText)
	stoppedByQuota := 0
	if e.memo.realmSig != "" {
		stoppedByQuota = e.stopCapped(st, next)
	}
	prev, _ := os.ReadFile(tomlPath)
	tomlChanged := string(prev) != tomlText
	var writeErr error
	if tomlChanged {
		writeErr = writeAtomic(tomlPath, []byte(tomlText), 0o644)
	}
	plan := firewall.Build(st)
	_ = os.WriteFile(filepath.Join(e.DataDir, "firewall.nft"), []byte(plan.NFT()), 0o644)
	_ = os.WriteFile(filepath.Join(e.DataDir, "firewall.iptables"), []byte(plan.LocalIPTablesScript()), 0o644)

	backend := firewall.NormalizeBackend(st.Settings.Firewall)
	spec := supervise.RunSpec{
		Bin: bin, Args: []string{"-c", tomlPath}, Dir: e.DataDir,
		LogPath: filepath.Join(e.DataDir, "realm.stderr.log"),
	}
	var run supervise.RunStatus
	var fw firewall.Status
	switch {
	case ctx.Err() != nil:
		// A canceled caller must not erase the PIDs of running workers,
		// particularly after an earlier quota decision stopped only one.
		spec.Want, spec.Hold, spec.Signature = true, true, e.memo.realmSig
		run = e.reconcile(spec)
	case !render.HasEnabled(st):
		run = e.reconcile(spec)
		e.memo.realmSig = ""
		fw = e.apply(ctx, firewall.Plan{Idle: true}, backend)
		if fw.Applied && fw.Error == "" {
			e.memo.plan = firewall.Plan{Idle: true}
			e.memo.havePlan = true
		}
	case writeErr != nil:
		if e.memo.realmSig != "" {
			spec.Want = true
			spec.Hold = true
			spec.Signature = e.memo.realmSig
			run = e.reconcile(spec)
		}
		cover := plan
		if e.memo.havePlan {
			cover = coverPlan(e.memo.plan, plan)
		}
		fw = e.apply(ctx, cover, backend)
		if firewallReady(fw) {
			e.memo.plan = cover
			e.memo.havePlan = true
		}
	default:
		cover := plan
		if e.memo.havePlan {
			cover = coverPlan(e.memo.plan, plan)
		}
		fw = e.apply(ctx, cover, backend)
		start := ctx.Err() == nil && firewallReady(fw)
		if start {
			spec.Want = true
			spec.Signature = desiredSig
			if mode == "ports" {
				spec.Units = portUnits(st, bin)
			}
			run = e.reconcile(spec)
			if run.Running {
				e.memo.realmSig = desiredSig
			} else {
				e.memo.realmSig = ""
			}
			if !samePorts(cover, plan) {
				narrow := e.apply(ctx, plan, backend)
				fw = narrow
				if firewallReady(narrow) {
					e.memo.plan = plan
					e.memo.havePlan = true
				}
			} else if firewallReady(fw) {
				e.memo.plan = plan
				e.memo.havePlan = true
			}
		} else if e.memo.realmSig != "" {
			spec.Want = true
			spec.Hold = true
			spec.Signature = e.memo.realmSig
			run = e.reconcile(spec)
		}
	}
	if e.Traffic != nil && !slices.Equal(run.PIDs, e.status.PIDs) {
		e.Traffic.RefreshSockets(configured, run.PIDs...)
	}
	// A running process can still be using the previous configuration.
	if writeErr != nil {
		run.Error = "写入 realm 配置失败：" + writeErr.Error()
	}
	reload := Reload{Mode: mode, Workers: len(run.PIDs), Kept: run.Kept, Started: run.Started, Stopped: run.Stopped + stoppedByQuota, Failed: run.Failed}
	if st.Settings.ReloadMode == "auto" {
		reload.AutoLimit = autoPortLimit
	}
	if spec.Hold && e.status.Reload.Mode != "" {
		reload.Mode = e.status.Reload.Mode
		reload.Kept = reload.Workers
	}
	restarted := reload.Stopped > 0 && reload.Started > 0 && reload.Kept == 0 && run.Running && run.Error == ""
	if run.Error != "" && run.Error != e.memo.realmErr {
		e.note("error", run.Error)
	} else if run.Error == "" && e.memo.realmErr != "" && run.Running {
		e.note("info", "realm 已开始转发")
	} else if mode == "ports" && (reload.Started+reload.Stopped) > 0 {
		e.note("info", fmt.Sprintf("按端口更新 · 保留 %d 个进程，启动 %d 个，停止 %d 个", reload.Kept, reload.Started, reload.Stopped))
	} else if restarted {
		e.note("info", "已更新单进程 Realm 配置并重启")
	}
	e.memo.realmErr = run.Error

	if fw.Error != "" && fw.Error != e.memo.fwErr {
		e.note("warn", "防火墙没有改成功："+fw.Error)
	} else if fw.Error == "" && fw.Applied && e.memo.fwErr != "" {
		e.note("info", "防火墙已按白名单更新")
	}
	e.memo.fwErr = fw.Error

	if run.Error == "" && firewallReady(fw) && ctx.Err() == nil {
		e.suspended = next
		e.retryTraffic = false
	} else if !maps.Equal(next, e.suspended) {
		// Keep retrying even if the cap is removed before the next tick.
		e.retryTraffic = true
	}
	e.status = Status{
		PIDs: run.PIDs, PortPIDs: run.Ports, Reload: reload,
		RealmRunning:    run.Running,
		RealmPID:        run.PID,
		RealmBin:        bin,
		RealmBinOK:      binErr == nil,
		ConfigPath:      tomlPath,
		LastSync:        model.Stamp(time.Now()),
		FirewallBackend: backend,
		FirewallError:   fw.Error,
		FirewallDetail:  fw.Detail,
		RealmError:      run.Error,
		DataDir:         e.DataDir,
	}
	return Result{
		RealmRestarted:  restarted,
		Reload:          reload,
		FirewallApplied: fw.Applied,
		FirewallError:   fw.Error,
		RealmError:      run.Error,
		Warnings:        Warnings(st, e.status),
	}
}

func (e *Engine) note(level, msg string) {
	_ = e.Store.Update(func(st *model.State) error {
		model.AddEvent(st, level, msg)
		return nil
	})
}

func Warnings(st model.State, status Status) []string {
	var out []string
	if !status.RealmBinOK {
		out = append(out, "还没有可用的 realm。在程序目录执行 realmctl realm install，或在设置里填已有的路径。")
	}
	enabled := 0
	for _, rule := range st.Rules {
		if rule.Enabled {
			enabled++
		}
	}
	filtering := st.Settings.Firewall != "off" && status.FirewallError == ""
	if st.Settings.Firewall == "off" && status.FirewallError == "" {
		out = append(out, "已关闭 realmctl 防火墙管理，来源白名单不会限制连接。")
	} else if filtering && enabled > 0 && firewall.SourceCount(st) == 0 {
		out = append(out, "白名单中没有可用的来源地址。转发端口将拒绝所有外部新连接。")
	}
	if filtering && enabled > 0 && firewall.SourceCount(st) > 0 {
		if count := firewall.Build(st).BlockedPorts(); count > 0 {
			out = append(out, fmt.Sprintf("%d 个监听端口没有可用的匹配来源，将拒绝外部新连接。", count))
		}
	}
	for _, item := range st.Allows {
		if filtering && item.Enabled && item.Kind == "cidr" {
			switch item.Value {
			case "0.0.0.0/0":
				out = append(out, "白名单允许所有 IPv4 来源访问采用此来源的端口。")
			case "::/0":
				out = append(out, "白名单允许所有 IPv6 来源访问采用此来源的端口。")
			}
		}
		if item.Enabled && item.Kind == "domain" && item.ResolveError != "" {
			if filtering && len(item.Resolved) > 0 {
				out = append(out, fmt.Sprintf("域名 %s 解析失败：%s。上次的地址还在放行", item.Value, item.ResolveError))
			} else {
				out = append(out, fmt.Sprintf("域名 %s 解析失败：%s", item.Value, item.ResolveError))
			}
		}
	}
	if status.FirewallError != "" {
		out = append(out, "防火墙没有改成功："+status.FirewallError)
	}
	if status.RealmBinOK && status.RealmError != "" {
		out = append(out, "realm 同步异常："+status.RealmError)
	}
	if out == nil {
		return []string{}
	}
	return out
}

type lookResult struct {
	ips []string
	err error
}

func lookupAll(ctx context.Context, hosts, servers []string, fn LookupFunc) map[string]lookResult {
	out := map[string]lookResult{}
	if fn == nil || len(hosts) == 0 {
		return out
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, host := range hosts {
		wg.Add(1)
		go func(host string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ips, err := fn(ctx, host, servers)
			mu.Lock()
			out[host] = lookResult{ips: ips, err: err}
			mu.Unlock()
		}(host)
	}
	wg.Wait()
	return out
}

func domainHosts(st model.State) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, item := range st.Allows {
		if !item.Enabled || item.Kind != "domain" {
			continue
		}
		if _, ok := seen[item.Value]; ok {
			continue
		}
		seen[item.Value] = struct{}{}
		out = append(out, item.Value)
	}
	sort.Strings(out)
	return out
}

func canonical(ips []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, ip := range ips {
		ip = strings.TrimSpace(ip)
		if ip == "" {
			continue
		}
		if _, ok := seen[ip]; ok {
			continue
		}
		seen[ip] = struct{}{}
		out = append(out, ip)
	}
	sort.Strings(out)
	return out
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func firewallReady(fw firewall.Status) bool {
	if fw.Applied && fw.Error == "" {
		return true
	}
	return strings.Contains(fw.Error, "当前系统不能改防火墙")
}

func (e *Engine) apply(ctx context.Context, plan firewall.Plan, backend string) firewall.Status {
	if e.Apply == nil {
		return firewall.Status{Applied: true, Backend: firewall.NormalizeBackend(backend)}
	}
	return e.Apply(ctx, plan, backend, e.DataDir)
}

func (e *Engine) reconcile(spec supervise.RunSpec) supervise.RunStatus {
	if e.Runner == nil {
		return supervise.RunStatus{Error: "没有进程管理"}
	}
	return e.Runner.Reconcile(spec)
}

func coverPlan(prev, next firewall.Plan) firewall.Plan {
	return firewall.Cover(prev, next)
}

func samePorts(a, b firewall.Plan) bool {
	return firewall.SamePorts(a.Ports, b.Ports)
}

func shortHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:8])
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
