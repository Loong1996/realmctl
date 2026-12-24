package api

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

type checkResult struct {
	code string
	ms   int64
}
type measured struct {
	completed time.Time
	done      chan struct{}
	result    checkResult
	until     time.Time
}
type pendingProbe struct {
	Path  string
	Actor workflow.Identity
}
type healthRuntime struct {
	mu        sync.Mutex
	samples   map[string][]workflow.Sample
	requests  []pendingProbe
	active    map[string]bool
	checks    map[string]*measured
	signal    chan struct{}
	dirty     bool
	nextSave  time.Time
	nextSweep time.Time
	epoch     uint64
	pending   int
	failed    bool
	corrupt   bool
}

func newHealth(db *workflow.DB) *healthRuntime {
	values, err := db.Samples()
	if values == nil {
		values = map[string][]workflow.Sample{}
	}
	changed := workflow.PruneSamples(values, db.Read(), db.Limits(), time.Now())
	return &healthRuntime{samples: values, dirty: changed, active: map[string]bool{}, checks: map[string]*measured{}, signal: make(chan struct{}, 1), failed: err != nil, corrupt: err != nil}
}
func (h *healthRuntime) enqueue(ids []string, l workflow.Limits) bool {
	return h.queue(ids, l, workflow.Identity{})
}
func (h *healthRuntime) queue(ids []string, l workflow.Limits, actor workflow.Identity) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	unique := []string{}
	for _, id := range ids {
		if !h.active[id] && !slices.Contains(unique, id) {
			unique = append(unique, id)
		}
	}
	if len(h.active)+len(unique) > l.CheckQueue {
		return false
	}
	for _, id := range unique {
		h.active[id] = true
		h.requests = append(h.requests, pendingProbe{id, actor})
	}
	select {
	case h.signal <- struct{}{}:
	default:
	}
	return true
}
func (h *healthRuntime) current(p workflow.Path, now time.Time) workflow.Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	var sample workflow.Sample
	if history := h.samples[p.ID]; len(history) > 0 {
		sample = history[0]
	}
	return sample.Current(p, now)
}
func (h *healthRuntime) history(id string) []workflow.Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.samples[id])
}
func (h *healthRuntime) stats() map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	return map[string]any{"queued": len(h.requests), "running": len(h.active) - len(h.requests), "storage_error": h.failed, "paths": len(h.samples)}
}

// A short, bounded cache merges identical shared-IX probes; results are
// namespaced by rule revision and server so they cannot follow an edit.
// Share evidence across routes, but never count a single cached failure
// or recovery more than once for the same path.
func (h *healthRuntime) once(ctx context.Context, key string, after time.Time, do func() checkResult) checkResult {
	h.mu.Lock()
	now := time.Now()
	if old := h.checks[key]; old != nil && (old.until.IsZero() || now.Before(old.until) && old.completed.After(after)) {
		h.mu.Unlock()
		select {
		case <-old.done:
			return old.result
		case <-ctx.Done():
			return checkResult{code: "timeout"}
		}
	}
	if len(h.checks) >= 512 && h.checks[key] == nil {
		for k, v := range h.checks {
			if !v.until.IsZero() && !now.Before(v.until) {
				delete(h.checks, k)
			}
		}
		if len(h.checks) >= 512 {
			h.mu.Unlock()
			return checkResult{code: "busy"}
		}
	}
	c := &measured{done: make(chan struct{})}
	h.checks[key] = c
	h.mu.Unlock()
	res := do()
	h.mu.Lock()
	c.result = res
	c.completed = time.Now()
	c.until = c.completed.Add(3 * time.Second)
	close(c.done)
	h.mu.Unlock()
	return res
}
func tcpCheck(ctx context.Context, host string, port int) checkResult {
	start := time.Now()
	d := net.Dialer{}
	conn, e := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	r := checkResult{code: "ok", ms: time.Since(start).Milliseconds()}
	if e != nil {
		r.code = "tcp_failed"
		if ctx.Err() != nil {
			r.code = "tcp_timeout"
		}
		return r
	}
	_ = conn.Close()
	return r
}
func (s *Server) targetCheck(ctx context.Context, id string, peer model.LinkedServer, r model.Rule, timeout time.Duration, after time.Time) checkResult {
	revision := ops.RuleRevision(r)
	return s.routeHealth.once(ctx, "next/"+id+"/"+revision, after, func() checkResult {
		child, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		if id == "local" {
			st := s.Engine.Store.Snapshot()
			if ops.CheckRule(&st, r.ID, revision) != nil {
				return checkResult{code: "changed"}
			}
			return tcpCheck(child, r.RemoteHost, r.RemotePort)
		}
		code, data, err := s.Peers.CheckRule(child, peer, r.ID, revision)
		var item struct {
			Status string `json:"status"`
			MS     int64  `json:"ms"`
		}
		if err != nil || code != 200 || json.Unmarshal(data, &item) != nil {
			return checkResult{code: "probe_unavailable"}
		}
		switch item.Status {
		case "ok":
			return checkResult{"ok", item.MS}
		case "failed":
			return checkResult{"tcp_failed", item.MS}
		case "dns":
			return checkResult{"dns", item.MS}
		}
		return checkResult{code: "probe_unavailable"}
	})
}

func (h *healthRuntime) store(sample workflow.Sample, c workflow.Catalog, l workflow.Limits) workflow.Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.active, sample.Path)
	if c.Paths[sample.Path].Revision != sample.Revision {
		return workflow.Sample{}
	}
	prev := h.samples[sample.Path]
	if len(prev) > 0 && prev[0].Revision == sample.Revision {
		sample.Resolve(prev[0], l)
	} else {
		sample.Resolve(workflow.Sample{}, l)
		prev = nil
	}
	h.samples[sample.Path] = append([]workflow.Sample{sample}, prev[:min(len(prev), l.HealthHistory-1)]...)
	h.dirty = true
	h.pending++
	// Bound the working set independently of the checkpoint interval.
	if h.pending >= 512 {
		workflow.TrimSamples(h.samples, c, l, time.Now())
		h.pending = 0
	}
	return sample
}
func (s *Server) flushHealth() { s.checkpointHealth(time.Now(), true) }

// Coalesce repeated probes. A full 16 MiB history should not be rewritten
// every five seconds. Latest live readings remain available immediately.
func (s *Server) checkpointHealth(now time.Time, force bool) {
	h := s.routeHealth
	c, l := s.flows.Read(), s.flows.Limits()
	h.mu.Lock()
	if force || h.epoch != c.Epoch || !now.Before(h.nextSweep) {
		h.dirty = workflow.PruneSamples(h.samples, c, l, now) || h.dirty
		h.epoch, h.nextSweep = c.Epoch, now.Add(5*time.Minute)
	}
	if !h.dirty || !force && now.Before(h.nextSave) {
		h.mu.Unlock()
		return
	}
	size := workflow.TrimSamples(h.samples, c, l, now)
	h.pending = 0
	h.dirty = false
	if h.corrupt {
		// Retain the unreadable on-disk evidence.
		h.mu.Unlock()
		return
	}
	copyOf := make(map[string][]workflow.Sample, len(h.samples))
	for k, v := range h.samples {
		copyOf[k] = v
	}
	h.mu.Unlock()
	err := s.flows.SaveSamples(copyOf)
	h.mu.Lock()
	h.failed = err != nil
	h.dirty = h.dirty || err != nil
	delay := min(300, max(30, size/(32<<10)))
	if err != nil {
		delay = 300
	}
	h.nextSave = now.Add(time.Duration(delay) * time.Second)
	h.mu.Unlock()
}
func (s *Server) scheduleHealth(now time.Time) {
	l, c := s.flows.Limits(), s.flows.Read()
	if !l.Auto || len(c.Paths) == 0 {
		return
	}
	type due struct {
		at time.Time
		id string
	}
	list := []due{}
	for _, p := range c.Paths {
		if !p.Enabled {
			continue
		}
		last := s.routeHealth.current(p, now)
		if now.Sub(last.At) >= time.Duration(l.Interval)*time.Second {
			list = append(list, due{last.At, p.ID})
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].at.Before(list[j].at) })
	for _, d := range list {
		if !s.routeHealth.enqueue([]string{d.id}, l) {
			break
		}
	}
}

func (s *Server) healthLoop(ctx context.Context) {
	h := s.routeHealth
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var wg sync.WaitGroup
	defer func() { wg.Wait(); s.flushHealth() }()
	s.scheduleHealth(time.Now())
	for ctx.Err() == nil {
		limit := s.flows.Limits()
		h.mu.Lock()
		for len(h.requests) > 0 && len(h.active)-len(h.requests) < limit.Checks {
			next := h.requests[0]
			h.requests[0] = pendingProbe{}
			h.requests = h.requests[1:]
			wg.Add(1)
			go func(probe pendingProbe) {
				defer wg.Done()
				s.runProbe(ctx, probe)
				select {
				case h.signal <- struct{}{}:
				default:
				}
			}(next)
		}
		h.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-h.signal:
		case now := <-tick.C:
			s.checkpointHealth(now, false)
			s.scheduleHealth(now)
		}
	}
}

func pointCheck(ctx context.Context, pt workflow.Point) checkResult {
	start := time.Now()
	client := integration.OutboundClient()
	defer client.CloseIdleConnections()
	req, e := http.NewRequestWithContext(ctx, "HEAD", pt.URL, nil)
	if e != nil {
		return checkResult{code: "invalid_probe"}
	}
	req.Header.Set("Cache-Control", "no-cache")
	res, e := client.Do(req)
	if e != nil {
		return checkResult{"https_failed", time.Since(start).Milliseconds()}
	}
	defer res.Body.Close()
	code := "ok"
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		code = "https_status"
	}
	return checkResult{code, time.Since(start).Milliseconds()}
}

func (s *Server) runProbe(parent context.Context, probe pendingProbe) {
	id := probe.Path
	config, l := s.flows.Read(), s.flows.Limits()
	row, ok := config.Paths[id]
	h := s.routeHealth
	if ok && probe.Actor.App != "" {
		p, valid := s.principal(workflow.Job{Identity: probe.Actor})
		ok = valid && (probe.Actor.Source == "panel" || pathsAuthorized(p, config, row, "health:check"))
	}
	if !ok || s.flows.Err() != nil {
		h.mu.Lock()
		delete(h.active, id)
		h.mu.Unlock()
		return
	}
	before := h.current(row, time.Now())
	timeout := time.Duration(l.Timeout) * time.Millisecond
	ctx, cancel := context.WithTimeout(parent, timeout*time.Duration(2*len(row.Hops)+2))
	defer cancel()
	result := s.measure(ctx, config, row, timeout)
	if parent.Err() != nil {
		h.mu.Lock()
		delete(h.active, id)
		h.mu.Unlock()
		return
	}
	// Timestamp evidence when the measurement has completed. A slow
	// management connection must not consume a new reading's lifetime.
	ttl := result.Until.Sub(result.At)
	result.At = time.Now().UTC()
	result.Until = result.At.Add(ttl)
	result = h.store(result, s.flows.Read(), l)
	if result.ID != "" && before.State != result.State {
		s.healthEvent(row, result)
	}
}
func (s *Server) measure(ctx context.Context, c workflow.Catalog, p workflow.Path, timeout time.Duration) workflow.Sample {
	return s.measureWith(ctx, c, p, timeout, s.loadNode)
}

// A path made from a saved server address has no application profile.
// Reconstruct only the exact saved endpoint for this measurement, without
// writing to the shared catalog or enabling probes by default.
func healthProfile(c workflow.Catalog, p workflow.Path, index int) (workflow.Profile, bool) {
	h := p.Hops[index]
	profile, explicit := panelProfile(c, h.Server)
	key := h.Address
	if index == 0 {
		key = p.ClientAddress
	}
	if p.App != "local-management" || key != serverAddressID {
		return profile, explicit
	}
	host, port := p.ClientHost, p.ClientPort
	if index > 0 {
		host, port = p.Hops[index-1].Host, p.Hops[index-1].Remote
	}
	if explicit {
		// A profile registered later must still cover this exact endpoint.
		for _, a := range profile.Addresses {
			if a.Host != host || a.Port(h.Port) != port || index == 0 && a.Kind == "private" || index > 0 && a.Kind == "client" {
				continue
			}
			a.ID = serverAddressID
			profile.Addresses = []workflow.Address{a}
			return profile, true
		}
		return profile, false
	}
	profile.Addresses = []workflow.Address{{ID: serverAddressID, Kind: "public", Host: host}}
	profile.Ports = []integration.Range{{Start: h.Port}}
	if index+1 < len(p.Hops) {
		profile.Next = []string{p.Hops[index+1].Server}
	} else {
		profile.Targets = []workflow.Target{{Host: h.Host, Ports: []integration.Range{{Start: h.Remote}}}}
	}
	return profile, true
}

func (s *Server) measureWith(ctx context.Context, c workflow.Catalog, p workflow.Path, timeout time.Duration, load func(context.Context, string) (NodeSummary, model.LinkedServer, int)) workflow.Sample {
	v := workflow.Reading(p, time.Now().UTC(), s.flows.Limits())
	fail := func(state, code string, hop int) workflow.Sample {
		v.State, v.Code, v.FailedHop = state, code, hop
		if p.TCP {
			v.TCP = state
		}
		return v
	}
	if !p.Enabled {
		return v
	}
	after := s.routeHealth.current(p, v.At).At
	complete := p.TCP
	var unresolved bool
	for i, h := range p.Hops {
		index := i + 1
		profile, ok := healthProfile(c, p, i)
		if !ok || profile.PortReason(h.Port) != "" || len(profile.Listen) > 0 && !slices.Contains(profile.Listen, h.Listen) || !workflow.Supports(profile.Protocols, p.TCP, p.UDP) {
			return fail("drift", "profile_changed", index)
		}
		n, peer, status := load(ctx, h.Server)
		if status != 200 {
			return fail("unknown", "management_unavailable", index)
		}
		if _, explicit := c.Profiles[h.Server]; !explicit && len(profile.Addresses) > 0 {
			host, err := ops.BusinessHost(n.EntryHost)
			if err != nil || host != profile.Addresses[0].Host {
				if i == 0 {
					return fail("drift", "entry_changed", 1)
				}
				return fail("drift", "next_changed", i)
			}
		}
		rule, found := ruleMap(n)[h.Rule]
		if !found {
			return fail("drift", "rule_missing", index)
		}
		if !rule.Enabled {
			return fail("paused", "rule_disabled", index)
		}
		if workflow.Fingerprint(rule) != h.Fingerprint {
			return fail("drift", "rule_changed", index)
		}
		if i+1 < len(p.Hops) {
			target := p.Hops[i+1]
			downstream, valid := healthProfile(c, p, i+1)
			a, ok := downstream.Address(target.Address, false)
			if !valid || !slices.Contains(profile.Next, target.Server) || !ok || a.Host != rule.RemoteHost || a.Port(target.Port) != rule.RemotePort {
				return fail("drift", "next_changed", index)
			}
		} else if !profile.Destination(rule) {
			return fail("drift", "target_changed", index)
		}
		live, measured := n.Live.Rules[h.Rule]
		if live.Paused || live.Listen == "paused" {
			return fail("paused", "quota_paused", index)
		}
		if n.Sync == "" {
			return fail("unknown", "sync_pending", index)
		}
		if n.FirewallError != "" {
			return fail("degraded", "firewall_error", index)
		}
		if !n.RealmRunning || slices.Contains(n.FailedPorts, h.Port) {
			return fail("down", "realm_stopped", index)
		}
		if !measured || live.Listen == "unknown" || live.Listen == "" {
			return fail("unknown", "listener_unverified", index)
		}
		if live.Listen != "ready" {
			return fail("down", "listener_missing", index)
		}
		hop := workflow.HopStatus{Hop: index, Code: "ok", Listen: live.Listen, Target: "unverified"}
		if p.TCP && profile.ProbeTargets && n.Role == "manage" {
			res := s.targetCheck(ctx, h.Server, peer, rule, timeout, after)
			hop.Target, hop.Latency = res.code, res.ms
			v.Latency += res.ms
			if res.code != "ok" {
				hop.Code = res.code
				v.Hops = append(v.Hops, hop)
				switch res.code {
				case "tcp_failed", "tcp_timeout", "dns":
					return fail("down", res.code, index)
				case "changed":
					return fail("drift", "rule_changed", index)
				default:
					return fail("unknown", "probe_unavailable", index)
				}
			}
		} else {
			complete = false
		}
		if n.RealmError != "" && len(n.FailedPorts) == 0 {
			unresolved = true
		}
		v.Hops = append(v.Hops, hop)
	}
	if len(p.Hops) == 0 {
		return fail("unknown", "no_hops", 0)
	}
	first := p.Hops[0]
	front, _ := healthProfile(c, p, 0)
	a, ok := front.Address(p.ClientAddress, true)
	if !ok || a.Host != p.ClientHost || a.Port(first.Port) != p.ClientPort {
		return fail("drift", "entry_changed", 1)
	}
	if p.TCP && front.ProbeEntry && (len(front.Ports) > 0 || first.Port != p.ClientPort) {
		res := s.routeHealth.once(ctx, "entry/"+net.JoinHostPort(p.ClientHost, strconv.Itoa(p.ClientPort)), after, func() checkResult {
			child, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return tcpCheck(child, p.ClientHost, p.ClientPort)
		})
		v.Entry = res.code
		v.Latency += res.ms
		if res.code != "ok" {
			if res.code == "busy" || res.code == "timeout" {
				return fail("unknown", "probe_unavailable", 1)
			}
			return fail("down", "entry_unreachable", 1)
		}
	} else {
		v.Entry = "unverified"
		complete = false
	}
	if unresolved {
		return fail("unknown", "sync_uncertain", 0)
	}
	if p.TCP {
		for _, pt := range c.Points {
			if pt.Path != p.ID || !pt.Probe || !s.publicPoint(pt, c) {
				continue
			}
			res := s.routeHealth.once(ctx, "point/"+pt.URL, after, func() checkResult {
				child, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				return pointCheck(child, pt)
			})
			v.EndToEnd = res.code
			v.Latency += res.ms
			if res.code != "ok" {
				return fail("degraded", "end_to_end_failed", 0)
			}
			complete = true
			break
		}
	}
	v.State, v.Code = "unverified", "tcp_unverified"
	if !p.TCP {
		v.Code = "udp_unverified"
	}
	if complete {
		v.State, v.TCP, v.Code = "up", "up", "ok"
	}
	return v
}
