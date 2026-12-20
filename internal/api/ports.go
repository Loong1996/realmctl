package api

import (
	"net"
	"slices"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

type portQuery struct {
	Ports  []int  `json:"ports,omitempty"`
	Start  int    `json:"start,omitempty"`
	Step   int    `json:"step,omitempty"`
	Count  int    `json:"count,omitempty"`
	Listen string `json:"listen_addr"`
	TCP    bool   `json:"tcp"`
	UDP    bool   `json:"udp"`
}
type portCheck struct {
	Port      int    `json:"port"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

type allocator struct {
	node      NodeSummary
	g         integration.Grant
	profile   workflow.Profile
	used      map[int]model.Rule
	reserved  map[int]bool
	candidate func(model.Rule) bool
}

func newAllocator(n NodeSummary, g integration.Grant, p workflow.Profile, hold map[int]bool) allocator {
	a := allocator{node: n, g: g, profile: p, used: map[int]model.Rule{}, reserved: hold}
	for _, r := range n.Rules {
		a.used[r.ListenPort] = r
	}
	return a
}
func (a allocator) conflict(want model.Rule, except string) string {
	p := want.ListenPort
	if !workflow.PortVisible(a.g, want) {
		return "port_out_of_range"
	}
	if reason := a.profile.PortReason(p); reason != "" {
		return reason
	}
	if p == 22 || p == 8687 || slices.Contains(a.node.Reserved, p) {
		return "reserved_port"
	}
	if a.reserved[p] {
		return "port_held"
	}
	if r, ok := a.used[p]; ok && r.ID != except {
		if workflow.Overlap(r, want) {
			return "listener_conflict"
		}
		return "exclusive_port"
	}
	return ""
}
func (a allocator) block(r model.Rule, start, count, step int) ([]int, bool) {
	if count <= 0 || count > 128 || step < 0 || step > 65535 || start < 0 || start > 65535 {
		return nil, false
	}
	step = max(1, step)
	if start == 0 && len(a.profile.Ports) > 0 {
		start = a.profile.Ports[0].Start
		for _, v := range a.profile.Ports {
			start = min(start, v.Start)
		}
	}
	if start == 0 {
		start = 1024
	}
	for lo := start; lo+(count-1)*step <= 65535; lo += step {
		ok := true
		for i := 0; i < count; i++ {
			r.ListenPort = lo + i*step
			if a.conflict(r, "") != "" || a.candidate != nil && !a.candidate(r) {
				lo += i * step
				ok = false
				break
			}
		}
		if ok {
			out := make([]int, count)
			for i := range out {
				out[i] = lo + i*step
			}
			return out, true
		}
	}
	return nil, false
}
func (v *externalRequest) portPlan(g integration.Grant) {
	v.audit.Action = "ports.check"
	if !g.Has("ports:read") {
		v.fail(403, "scope_denied")
		return
	}
	var q portQuery
	if code := appBody(v.r, &q, 8192); code != 0 {
		v.fail(code, "invalid_body")
		return
	}
	ip := net.ParseIP(q.Listen)
	if ip == nil || (!q.TCP && !q.UDP) || len(q.Ports) > 128 || len(q.Ports) > 0 && (q.Start != 0 || q.Count != 0 || q.Step != 0) ||
		len(q.Ports) == 0 && (q.Count < 1 || q.Count > 128 || q.Step < 0 || q.Step > 65535 || q.Start < 0 || q.Start > 65535) {
		v.fail(400, "invalid_port_request")
		return
	}
	n, _, ok := v.node(g)
	if !ok {
		return
	}
	profile := v.server.flows.Read().Profiles[g.Server]
	if len(profile.Listen) > 0 && !slices.Contains(profile.Listen, ip.String()) || !workflow.Supports(profile.Protocols, q.TCP, q.UDP) {
		v.fail(403, "bind_denied")
		return
	}
	a := newAllocator(n, g, profile, v.server.flows.Held(g.Server, "", time.Now()))
	rule := model.Rule{ListenAddr: ip.String(), TCP: q.TCP, UDP: q.UDP}
	if len(q.Ports) == 0 {
		q.Ports, ok = a.block(rule, q.Start, q.Count, q.Step)
		if !ok {
			v.fail(409, "ports_exhausted")
			return
		}
	}
	out := []portCheck{}
	for _, port := range q.Ports {
		rule.ListenPort = port
		why := a.conflict(rule, "")
		out = append(out, portCheck{port, why == "", why})
	}
	v.w.Header().Set("ETag", v.validator(g, n, ""))
	v.send(200, map[string]any{"items": out, "reserved": false})
}
