package engine

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"realmctl/internal/firewall"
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

	interval := pre.Settings.DNSIntervalSec
	if interval < 15 {
		interval = 15
	}
	grace := time.Duration(interval) * time.Second * 3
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
				if len(item.Resolved) > 0 && !fresh(item.ResolvedAt, now, grace) {
					item.Resolved = []string{}
					model.AddEvent(st, "warn", fmt.Sprintf("域名 %s 解析失败已超过 %s，已撤掉旧地址", item.Value, grace))
					continue
				}
				if prevErr != msg {
					if len(item.Resolved) > 0 {
						model.AddEvent(st, "warn", fmt.Sprintf("域名 %s 解析失败：%s。上次的地址还在放行", item.Value, msg))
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

	st := e.Store.Snapshot()
	tomlText := render.Toml(st, filepath.Join(e.DataDir, "realm.log"))
	tomlPath := filepath.Join(e.DataDir, "realm.toml")
	bin := paths.ResolveRealm(e.ExeDir, st.Settings.RealmBin)
	_, binErr := os.Stat(bin)
	desiredSig := shortHash(bin + "\n" + tomlText)
	prev, _ := os.ReadFile(tomlPath)
	tomlChanged := string(prev) != tomlText
	writeOK := true
	if tomlChanged {
		if err := writeAtomic(tomlPath, []byte(tomlText), 0o644); err != nil {
			writeOK = false
			e.note("error", "写入 realm 配置失败："+err.Error())
		}
	}
	runSig := desiredSig
	if !writeOK {
		switch {
		case e.memo.realmSig != "":
			runSig = e.memo.realmSig
		case len(prev) > 0:
			runSig = shortHash(bin + "\n" + string(prev))
		default:
			runSig = ""
		}
	}
	plan := firewall.Build(st)
	_ = os.WriteFile(filepath.Join(e.DataDir, "firewall.nft"), []byte(plan.NFT()), 0o644)
	_ = os.WriteFile(filepath.Join(e.DataDir, "firewall.iptables"), []byte(plan.IPTablesScript(true)), 0o644)

	backend := firewall.NormalizeBackend(st.Settings.Firewall)
	spec := supervise.RunSpec{
		Bin: bin, Args: []string{"-c", tomlPath}, Dir: e.DataDir,
		LogPath: filepath.Join(e.DataDir, "realm.stderr.log"),
	}
	var run supervise.RunStatus
	var fw firewall.Status
	switch {
	case ctx.Err() != nil:
	case !render.HasEnabled(st):
		run = e.reconcile(spec)
		e.memo.realmSig = ""
		fw = e.apply(ctx, firewall.Plan{Idle: true}, backend)
		if fw.Applied && fw.Error == "" {
			e.memo.plan = firewall.Plan{Idle: true}
			e.memo.havePlan = true
		}
	case !writeOK:
		if e.memo.realmSig != "" {
			spec.Want = true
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
			spec.Signature = runSig
			run = e.reconcile(spec)
			if run.Error == "" && run.Running {
				e.memo.realmSig = runSig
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
		} else if e.memo.realmSig != "" && ctx.Err() == nil {
			run = e.reconcile(supervise.RunSpec{
				Bin: bin, Args: []string{"-c", tomlPath}, Dir: e.DataDir,
				LogPath:   filepath.Join(e.DataDir, "realm.stderr.log"),
				Want:      true,
				Signature: e.memo.realmSig,
			})
		}
	}
	restarted := tomlChanged && writeOK && run.Running && run.Error == ""
	if run.Error != "" && run.Error != e.memo.realmErr {
		e.note("error", run.Error)
	} else if run.Error == "" && e.memo.realmErr != "" && run.Running {
		e.note("info", "realm 已开始转发")
	} else if restarted {
		e.note("info", "realm 配置已更新，已重启")
	}
	e.memo.realmErr = run.Error

	if fw.Error != "" && fw.Error != e.memo.fwErr {
		e.note("warn", "防火墙没有改成功："+fw.Error)
	} else if fw.Error == "" && fw.Applied && e.memo.fwErr != "" {
		e.note("info", "防火墙已按白名单更新")
	}
	e.memo.fwErr = fw.Error

	e.status = Status{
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
	snap := e.Store.Snapshot()
	return Result{
		RealmRestarted:  restarted,
		FirewallApplied: fw.Applied,
		FirewallError:   fw.Error,
		RealmError:      run.Error,
		Warnings:        Warnings(snap, e.status),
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
	if enabled > 0 && firewall.SourceCount(st) == 0 {
		out = append(out, "来源白名单是空的。这些转发端口会拒绝所有新连接。")
	}
	for _, item := range st.Allows {
		if item.Enabled && item.Kind == "domain" && item.ResolveError != "" {
			if len(item.Resolved) > 0 {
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
		out = append(out, "realm 没有跑起来："+status.RealmError)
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
			cctx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			ips, err := fn(cctx, host, servers)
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
	out := next
	out.TCPPorts = unionInts(prev.TCPPorts, next.TCPPorts)
	out.UDPPorts = unionInts(prev.UDPPorts, next.UDPPorts)
	out.Idle = len(out.TCPPorts) == 0 && len(out.UDPPorts) == 0
	return out
}

func samePorts(a, b firewall.Plan) bool {
	return sameInts(a.TCPPorts, b.TCPPorts) && sameInts(a.UDPPorts, b.UDPPorts)
}

func unionInts(a, b []int) []int {
	set := map[int]struct{}{}
	for _, n := range a {
		set[n] = struct{}{}
	}
	for _, n := range b {
		set[n] = struct{}{}
	}
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
	return out
}

func sameInts(a, b []int) bool {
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

func fresh(stamp string, now time.Time, grace time.Duration) bool {
	t, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return false
	}
	return now.Sub(t) < grace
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
