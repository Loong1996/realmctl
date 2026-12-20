package meter

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

type Bytes struct {
	RX uint64 `json:"rx"`
	TX uint64 `json:"tx"`
}

func (b Bytes) add(inc Bytes) Bytes { return Bytes{b.RX + inc.RX, b.TX + inc.TX} }
func diff(cur, prev Bytes) Bytes {
	// Recreated interfaces or reset counters are a fresh baseline, never
	// subtract through zero and invent enormous traffic.
	if cur.RX < prev.RX || cur.TX < prev.TX {
		return Bytes{}
	}
	return Bytes{cur.RX - prev.RX, cur.TX - prev.TX}
}

type Flow struct {
	Total     Bytes   `json:"total"`
	RXSpeed   float64 `json:"rx_speed"`
	TXSpeed   float64 `json:"tx_speed"`
	Available bool    `json:"available"`
}
type Sides struct {
	Client   Flow `json:"client"`
	Upstream Flow `json:"upstream"`
	Combined Flow `json:"combined"`
}
type Rule struct {
	Flow
	Upstream Flow   `json:"upstream"`
	Combined Flow   `json:"combined"`
	Shared   bool   `json:"upstream_shared,omitempty"`
	Paused   bool   `json:"paused,omitempty"`
	Listen   string `json:"listen"`
	TCP      int    `json:"tcp_connections"`
	UDP      *int   `json:"udp_flows,omitempty"`
}
type Live struct {
	Backend    string           `json:"backend,omitempty"`
	Sides      Sides            `json:"sides"`
	Targets    map[string]Sides `json:"targets,omitempty"`
	Quotas     []Usage          `json:"quotas,omitempty"`
	Interfaces []Interface      `json:"interfaces,omitempty"`
	At         string           `json:"at"`
	Host       Flow             `json:"host"`
	Rules      map[string]Rule  `json:"rules"`
	Enabled    bool             `json:"enabled"`
	Problem    string           `json:"problem,omitempty"`
}
type Point struct {
	Date string `json:"date"`
	Bytes
}
type Report struct {
	Live
	Days   []Point `json:"days"`
	Months []Point `json:"months"`
}
type disk struct {
	RolledAt   string                      `json:"rolled_at,omitempty"`
	Gaps       map[string]map[string]bool  `json:"incomplete_days,omitempty"`
	Generation string                      `json:"generation,omitempty"`
	KernelID   string                      `json:"kernel_id,omitempty"`
	Kernels    map[string]*ledger          `json:"kernels,omitempty"`
	Devices    map[string]nicSample        `json:"interfaces,omitempty"`
	Updated    time.Time                   `json:"updated_at,omitempty"`
	Total      map[string]Bytes            `json:"total"`
	Daily      map[string]map[string]Bytes `json:"daily"`
	Monthly    map[string]map[string]Bytes `json:"monthly"`
}
type Collector struct {
	failed                       atomic.Bool
	retryAfter                   time.Time
	mu                           sync.RWMutex
	work                         sync.Mutex
	dir                          string
	data                         disk
	view                         Live
	last, baseTime               time.Time
	pending                      map[string]Bytes
	reconfigured                 bool
	installed                    map[string]bool
	increments                   map[string]Bytes
	backend                      string
	issue                        string
	loadErr, nicIssue, kernelGap bool
	lastRules                    []model.Rule
	lastConfig                   model.TrafficPolicy
	lastOn                       bool
	names                        map[string][]string
	dnsAt                        time.Time
	servers                      []string
	Lookup                       func(context.Context, string, []string) ([]string, error)
}

func kernelID() string {
	id, e := os.ReadFile("/proc/sys/kernel/random/boot_id")
	ns, err := os.Readlink("/proc/self/ns/net")
	if e != nil || err != nil {
		return ""
	}
	return strings.TrimSpace(string(id)) + "/" + ns
}
func New(dir string) *Collector {
	c := &Collector{dir: dir, pending: map[string]Bytes{}, installed: map[string]bool{}, names: map[string][]string{}}
	raw, err := readTraffic(filepath.Join(dir, "traffic.json"), storage.TrafficSnapshotBytes)
	if err == nil {
		if json.Unmarshal(raw, &c.data) != nil || c.data.Total == nil || c.data.Daily == nil || c.data.Monthly == nil {
			c.loadErr = true
			c.data = disk{}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		c.loadErr = true
	}
	for k, l := range c.data.Kernels {
		if l == nil || l.Slots == nil || l.Last == nil || k != "nft" && k != "iptables4" && k != "iptables6" {
			c.loadErr = true
		}
	}
	if c.data.Total == nil {
		c.data.Total = map[string]Bytes{}
	}
	if c.data.Daily == nil {
		c.data.Daily = map[string]map[string]Bytes{}
	}
	if c.data.Monthly == nil {
		c.data.Monthly = map[string]map[string]Bytes{}
	}
	if !c.loadErr && c.recoverRecent() != nil {
		c.loadErr = true
	}
	boot := kernelID()
	if c.data.KernelID != boot || boot == "" {
		c.kernelGap = len(c.data.Kernels) > 0
		c.data.Devices = nil
		c.data.Kernels = nil
	}
	c.data.KernelID = boot
	if c.data.Kernels == nil {
		c.data.Kernels = map[string]*ledger{}
	}
	c.view.Rules = map[string]Rule{}
	c.failed.Store(c.loadErr)
	return c
}
func addPeriod(series map[string]map[string]Bytes, date, id string, v Bytes, keep int) {
	if series[date] == nil {
		series[date] = map[string]Bytes{}
		if len(series) > keep {
			earliest := date
			for k := range series {
				if k < earliest {
					earliest = k
				}
			}
			delete(series, earliest)
			if date == earliest {
				return
			}
		}
	}
	series[date][id] = series[date][id].add(v)
}
func (c *Collector) record(now time.Time, id string, b Bytes, ready bool) Flow {
	v := Flow{Total: c.data.Total[id], Available: ready}
	if !ready {
		return v
	}
	addPeriod(c.data.Daily, now.Format("2006-01-02"), id, b, storage.TrafficDays)
	addPeriod(c.data.Monthly, now.Format("2006-01"), id, b, storage.TrafficMonths)
	v.Total = v.Total.add(b)
	c.data.Total[id] = v.Total
	if elapsed := now.Sub(c.last).Seconds(); !c.last.IsZero() && elapsed > 0 {
		v.RXSpeed = float64(b.RX) / elapsed
		v.TXSpeed = float64(b.TX) / elapsed
	}
	return v
}
func (c *Collector) Snapshot() Live {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.view // views, including the rules map, are immutable once published
}
func (c *Collector) Report(id string) Report { return c.History(id, "client") }
func (c *Collector) History(id, side string) Report {
	c.work.Lock()
	defer c.work.Unlock()
	return Report{c.Snapshot(), points(c.data.Daily, id, side), points(c.data.Monthly, id, side)}
}
func points(series map[string]map[string]Bytes, id, side string) []Point {
	out := []Point{}
	for date, data := range series {
		_, cl := data[id]
		_, up := data[leg(id, true)]
		if (side != "upstream" && cl) || (side != "client" && up) {
			b := sumFor(data, id, side)
			out = append(out, Point{date, b})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func (c *Collector) addProblem(msg string) {
	if c.issue == "" {
		c.issue = msg
	} else if !strings.Contains(c.issue, msg) {
		c.issue += "。" + msg
	}
}

func (c *Collector) flow(now time.Time, key, side string, ok bool) Flow {
	v := Flow{Total: sumFor(c.data.Total, key, side), Available: ok}
	if secs := now.Sub(c.last).Seconds(); ok && !c.last.IsZero() && secs > 0 {
		b := sumFor(c.increments, key, side)
		v.RXSpeed = float64(b.RX) / secs
		v.TXSpeed = float64(b.TX) / secs
	}
	return v
}
func (c *Collector) sides(now time.Time, key string, client, upstream bool) Sides {
	return Sides{c.flow(now, key, "client", client), c.flow(now, key, "upstream", upstream), c.flow(now, key, "combined", client && upstream)}
}

// The lookup only describes a destination for accounting. It never changes
// the endpoint, DNS policy or path used by Realm itself.
func (c *Collector) lookupTargets(ctx context.Context, now time.Time, st model.State) {
	if c.Lookup == nil || !st.Settings.Metering {
		return
	}
	fresh := now.Before(c.dnsAt) && reflect.DeepEqual(st.Settings.Nameservers, c.servers)
	next := map[string][]string{}
	pending := []string{}
	for _, r := range st.Rules {
		if !r.Enabled || net.ParseIP(r.RemoteHost) != nil {
			continue
		}
		if _, ok := next[r.RemoteHost]; ok {
			continue
		}
		existing, ok := c.names[r.RemoteHost]
		if fresh && ok {
			next[r.RemoteHost] = existing
			continue
		}
		pending = append(pending, r.RemoteHost)
		next[r.RemoteHost] = nil
	}
	if len(pending) > 0 {
		deadline, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
		defer cancel()
		var lock sync.Mutex
		var wg sync.WaitGroup
		jobs := make(chan string, len(pending))
		for _, host := range pending {
			jobs <- host
		}
		close(jobs)
		for i := 0; i < min(len(pending), 8); i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for host := range jobs {
					if deadline.Err() != nil {
						return
					}
					ips, err := c.Lookup(deadline, host, st.Settings.Nameservers)
					if err == nil && len(ips) > 0 {
						lock.Lock()
						next[host] = ips[:min(64, len(ips))]
						lock.Unlock()
					}
				}
			}()
		}
		wg.Wait()
	}
	if !fresh {
		c.dnsAt = now.Add(time.Duration(max(15, st.Settings.DNSIntervalSec)) * time.Second)
	}
	c.names = next
	c.servers = append([]string(nil), st.Settings.Nameservers...)
}

func (c *Collector) Sample(ctx context.Context, st model.State, pids ...int) {
	c.work.Lock()
	defer c.work.Unlock()
	c.sample(ctx, st, pids...)
}

// Prepare is called before changing listeners. It also restores the last
// billing cycle before a restarted daemon is allowed to start Realm.
func (c *Collector) Prepare(ctx context.Context, st model.State, pids ...int) Live {
	c.work.Lock()
	defer c.work.Unlock()
	if c.last.IsZero() || c.lastOn != st.Settings.Metering || !reflect.DeepEqual(c.lastRules, st.Rules) || !reflect.DeepEqual(c.lastConfig, st.TrafficConfig()) {
		c.sample(ctx, st, pids...)
	}
	return c.Snapshot()
}

func (c *Collector) sample(ctx context.Context, st model.State, pids ...int) {
	if ctx.Err() != nil {
		return
	}
	if !c.retry(time.Now()) {
		view := Live{Enabled: st.Settings.Metering, Rules: map[string]Rule{}, Quotas: c.usage(time.Now(), st, plan{}, false), Problem: "流量记录未能安全保存，保留原文件，计量暂不可用。请检查容量、权限或文件完整性"}
		for i := range view.Quotas {
			view.Quotas[i].Incomplete = true
		}
		c.mu.Lock()
		c.view = view
		c.mu.Unlock()
		return
	}
	if runtime.GOOS != "linux" {
		c.nicIssue = true
		view := Live{Enabled: st.Settings.Metering, Rules: map[string]Rule{}, Quotas: c.usage(time.Now(), st, plan{}, false)}
		if st.Settings.Metering || len(view.Quotas) > 0 {
			view.Problem = "当前系统没有 Linux 计量能力，仅显示已保存的配置和历史数据"
		}
		c.mu.Lock()
		c.view = view
		c.mu.Unlock()
		return
	}
	c.issue = ""
	cfg := st.TrafficConfig()
	c.lookupTargets(ctx, time.Now(), st)
	if ctx.Err() != nil {
		return
	}
	now := time.Now()
	c.increments = map[string]Bytes{}
	c.data.Updated = now
	hostOK := c.sampleHost(now, cfg)
	// Restore caps before attaching matches. A suspended listener must
	// not keep charging for unrelated packets sent to its former port.
	initial := c.usage(now, st, plan{}, true)
	active := Effective(st, Live{Quotas: initial})
	p := newPlan()
	if st.Settings.Metering {
		p = buildPlan(active.Rules, c.names)
	}
	ready := c.updateKernel(ctx, now, cfg.Backend, p)
	c.noteGaps(now, active, p, ready)
	quotas := c.usage(now, active, p, ready)
	paused := pauseMap(quotas, st.Rules)
	for st.Settings.Metering && ready && !maps.Equal(paused, pauseMap(initial, st.Rules)) {
		initial = quotas
		active = Effective(st, Live{Quotas: quotas})
		p = buildPlan(active.Rules, c.names)
		ready = c.updateKernel(ctx, now, cfg.Backend, p)
		c.noteGaps(now, active, p, ready)
		quotas = c.usage(now, active, p, ready)
		paused = pauseMap(quotas, st.Rules)
	}
	view := Live{At: model.Stamp(now), Enabled: st.Settings.Metering, Backend: c.backend, Host: c.flow(now, "", "host", hostOK),
		Rules: map[string]Rule{}, Targets: map[string]Sides{}, Interfaces: Interfaces(cfg)}
	view.Quotas = quotas
	targets := map[string]bool{}
	unknown := map[string]bool{}
	for _, r := range st.Rules {
		targets[r.RemoteHost] = targets[r.RemoteHost] || (r.Enabled && !paused[r.ID])
		if p.unresolved[r.ID] {
			unknown[r.RemoteHost] = true
		}
		active := ready && r.Enabled && !paused[r.ID]
		side := c.sides(now, r.ID, active, active && !p.shared[r.ID] && !p.unresolved[r.ID])
		v := Rule{Flow: side.Client, Upstream: side.Upstream, Combined: side.Combined, Shared: p.shared[r.ID], Paused: paused[r.ID], Listen: "unknown", TCP: -1}
		view.Rules[r.ID] = v
	}
	updateSockets(&view, st.Rules, pids)
	for name, active := range targets {
		view.Targets[name] = c.sides(now, bucket("target", name), ready && active, ready && active && !unknown[name] && !p.ambiguous[name])
	}
	view.Sides = c.sides(now, bucket("server", ""), ready, ready && len(unknown) == 0)
	c.lastOn = st.Settings.Metering
	c.lastRules = append([]model.Rule{}, st.Rules...)
	c.lastConfig = cfg
	if c.failed.Load() || c.checkpoint(now) != nil {
		c.failed.Store(true)
		c.retryAfter = now.Add(time.Minute)
		for i := range view.Quotas {
			view.Quotas[i].Incomplete = true
		}
		c.addProblem("流量写盘失败，原文件保留。请检查磁盘空间、文件权限和计量容量")
	}
	c.last = now
	c.kernelGap = false
	view.Problem = c.issue
	c.mu.Lock()
	c.view = view
	c.mu.Unlock()
}

// RefreshSockets publishes the new listener state immediately after workers
// change. Keep the counter sample and its timestamp intact.
func (c *Collector) RefreshSockets(rules []model.Rule, pids ...int) {
	if runtime.GOOS != "linux" {
		return
	}
	c.work.Lock()
	defer c.work.Unlock()
	view := c.Snapshot()
	view.Rules = maps.Clone(view.Rules)
	updateSockets(&view, rules, pids)
	c.mu.Lock()
	c.view = view
	c.mu.Unlock()
}
func updateSockets(view *Live, rules []model.Rule, pids []int) {
	sockets, known := ProcessSockets(pids...)
	udp, udpKnown := udpCounts(rules)
	for _, r := range rules {
		v, ok := view.Rules[r.ID]
		if !ok {
			continue
		}
		v.Listen, v.TCP, v.UDP = "unknown", -1, nil
		switch {
		case !r.Enabled:
			v.Listen = "disabled"
		case v.Paused:
			v.Listen = "paused"
		case len(pids) == 0 || pids[0] <= 0:
			v.Listen = "stopped"
		case known:
			s := sockets[r.ListenPort]
			if (!r.TCP || s.TCP) && (!r.UDP || s.UDP) {
				v.Listen = "ready"
			} else {
				v.Listen = "missing"
			}
			if r.TCP {
				v.TCP = s.Established
			}
			if r.UDP && udpKnown {
				n := udp[r.ListenPort]
				v.UDP = &n
			}
		}
		view.Rules[r.ID] = v
	}
}

// Settle after the forwarding process has stopped. When a read fails keep
// the existing ledger and kernel objects for a subsequent recovery attempt.
func (c *Collector) Close() {
	c.work.Lock()
	defer c.work.Unlock()
	if c.loadErr || c.last.IsZero() {
		return
	}
	now := time.Now()
	if runtime.GOOS == "linux" {
		c.increments = map[string]Bytes{}
		c.sampleHost(now, c.lastConfig)
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		_ = c.reconcile(ctx, now, "", nil)
	}
	c.data.Updated = now
	_ = c.persist()
}

// Series shares the same local-day buckets as the quota engine.
type Series struct {
	IncompleteDays []string `json:"incomplete_days,omitempty"`
	Total          Bytes    `json:"total"`
	Days           []Point  `json:"days"`
	Months         []Point  `json:"months"`
}

func (c *Collector) Series(scope, ref, side string) Series {
	key := bucket(scope, ref)
	if side == "host" {
		key = ""
	}
	c.work.Lock()
	defer c.work.Unlock()
	return Series{Total: sumFor(c.data.Total, key, side), Days: points(c.data.Daily, key, side), Months: points(c.data.Monthly, key, side), IncompleteDays: c.missingDays(key, side)}
}
