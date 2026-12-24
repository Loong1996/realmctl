package api

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

type pathBuilder struct {
	*planBuilder
	edited   map[string]bool
	modified map[string]model.Rule
	edges    map[string]map[string]bool
	paths    map[string]workflow.Path
}

func sameEndpoint(x, y model.Rule) bool {
	return x.ListenAddr == y.ListenAddr && x.ListenPort == y.ListenPort && x.TCP == y.TCP && x.UDP == y.UDP && x.RemoteHost == y.RemoteHost && x.RemotePort == y.RemotePort && x.Enabled == y.Enabled
}
func synthetic(id string) bool { return strings.HasPrefix(id, "@") }

// This ID cannot collide with user-defined address IDs. Only the local
// owner may choose the saved forwarding address in place of a profile.
// The node revision binds that choice to the exact preview. No application
// permissions, probe permissions or global profiles are created here.
const serverAddressID = "@server"

func (b *pathBuilder) canUseDefault(server string) bool {
	return b.p.Source == "panel" && b.p.Subject == "owner" && b.grants[server].Internal
}

func (b *pathBuilder) address(server, key string, entry bool) (workflow.Address, bool) {
	if profile, registered := b.c.Profiles[server]; registered {
		return profile.Address(key, entry)
	}
	if key != serverAddressID || !b.canUseDefault(server) {
		return workflow.Address{}, false
	}
	host, err := ops.BusinessHost(b.nodes[server].EntryHost)
	return workflow.Address{ID: serverAddressID, Kind: "public", Host: host}, err == nil
}

func (b *pathBuilder) permit(server, id string) *planFault {
	if bad := b.node(server); bad != nil {
		return bad
	}
	g := b.grants[server]
	if !g.Has("paths:write") || !g.Has("paths:read") || !g.Has("targets:read") || g.Mode == integration.ReadOnly || len(g.Paths) > 0 && !slices.Contains(g.Paths, id) {
		return fault(403, "path_denied")
	}
	if _, ok := b.c.Profiles[server]; !ok && !b.canUseDefault(server) {
		return fault(403, "profile_required")
	}
	return nil
}
func (b *pathBuilder) decide(d workflow.Decision) *planFault {
	if !d.Allowed() {
		return fault(403, d.Reason)
	}
	b.plan.Decision = b.plan.Decision.Combine(d)
	return nil
}
func (b *pathBuilder) addEdge(first, last string) {
	if b.edges[last] == nil {
		b.edges[last] = map[string]bool{}
	}
	b.edges[last][first] = true
}

// Bring up the replacement chain before removing orphaned listeners.
// A server may therefore have two independently receipted steps. The second
// is conditional on the first step's exact read-back revision.
func (b *pathBuilder) sequence() *planFault {
	for _, retire := range []bool{false, true} {
		byServer := map[string][]ops.RuleEdit{}
		for id, changes := range b.batches {
			for _, change := range changes {
				if (change.Action == "delete") == retire {
					byServer[id] = append(byServer[id], change)
				}
			}
		}
		b.edges = map[string]map[string]bool{}
		for _, edit := range b.plan.Bindings {
			path := edit.After
			if retire {
				path = edit.Before
			}
			if path == nil || edit.Action == "detach" {
				continue
			}
			last := ""
			for _, hop := range path.Hops {
				if len(byServer[hop.Server]) == 0 {
					continue
				}
				if last != "" {
					if retire {
						b.addEdge(last, hop.Server)
					} else {
						b.addEdge(hop.Server, last)
					}
				}
				last = hop.Server
			}
		}
		done := map[string]bool{}
		ordered := make([]string, 0, len(byServer))
		for id := range byServer {
			ordered = append(ordered, id)
		}
		sort.Strings(ordered)
		for len(done) < len(ordered) {
			prior := len(done)
			for _, id := range ordered {
				if done[id] {
					continue
				}
				ready := true
				for dep := range b.edges[id] {
					if !done[dep] {
						ready = false
						break
					}
				}
				if ready {
					done[id] = true
					b.order = append(b.order, plannedBatch{id, byServer[id]})
				}
			}
			if prior == len(done) {
				return fault(409, "dependency_cycle")
			}
		}
	}
	return nil
}

func (b *pathBuilder) prior(edit workflow.PathEdit) (*workflow.Path, *planFault) {
	if edit.Action == "create" {
		return nil, nil
	}
	old, ok := b.c.Paths[edit.ID]
	if !ok || old.App != b.p.ID || old.Tenant != b.p.Tenant {
		return nil, fault(404, "not_found")
	}
	for i, h := range old.Hops {
		if bad := b.permit(h.Server, old.ID); bad != nil {
			return nil, bad
		}
		g := b.grants[h.Server]
		rule, ok := b.alloc[h.Server].used[h.Port]
		if !ok || rule.ID != h.Rule || workflow.Fingerprint(rule) != h.Fingerprint {
			if edit.Action == "detach" && b.p.Source == "panel" {
				continue
			}
			return nil, fault(409, "configuration_drift")
		}
		if !g.Sees(h.Rule) {
			return nil, fault(403, "resource_denied")
		}
		next := ""
		if i+1 < len(old.Hops) {
			next = old.Hops[i+1].Server
		}
		if bad := b.decide(b.c.Decide(b.p.Application, g, "reuse", rule, next)); bad != nil {
			return nil, bad
		}
	}
	return &old, nil
}
func (b *pathBuilder) pathID(index int, q *workflow.Spec) string {
	if q.External != "" {
		return workflow.Hash([]string{b.p.ID, b.p.Tenant, q.External})[:32]
	}
	return workflow.Hash([]any{b.p.ID, b.p.Tenant, index, *q})[:32]
}
func (b *pathBuilder) bind(index int, edit workflow.PathEdit, old *workflow.Path) (*workflow.Path, *planFault) {
	q := edit.Spec
	if q == nil {
		return nil, nil
	}
	id := edit.ID
	if old == nil {
		id = b.pathID(index, q)
		if _, ok := b.paths[id]; ok {
			return nil, fault(409, "path_exists")
		}
		if _, ok := b.c.Paths[id]; ok {
			return nil, fault(409, "path_exists")
		}
	} else if q.External != old.External {
		return nil, fault(409, "external_id_immutable")
	}
	for _, link := range q.Hops {
		if bad := b.permit(link.Server, id); bad != nil {
			return nil, bad
		}
	}
	client, ok := b.address(q.Hops[0].Server, q.Client, true)
	if !ok {
		return nil, fault(409, "client_address_required")
	}
	path := workflow.Path{ID: id, Name: q.Name, Group: q.Group, Priority: q.Priority, External: q.External, App: b.p.ID, Tenant: b.p.Tenant, ClientHost: client.Host, ClientAddress: client.ID, TCP: q.TCP, UDP: q.UDP, Enabled: *q.Enabled, Hops: make([]workflow.Hop, len(q.Hops))}
	if old != nil {
		path.Created = old.Created
	}
	host, port, next := q.Host, q.Port, ""
	for i := len(q.Hops) - 1; i >= 0; i-- {
		link := q.Hops[i]
		want := model.Rule{Name: q.Name, ListenAddr: link.Listen, ListenPort: link.Port, RemoteHost: host, RemotePort: port, TCP: q.TCP, UDP: q.UDP, Enabled: *q.Enabled}
		// The legacy rule name has a shorter limit than a logical path.
		if text := []rune(want.Name); len(text) > 64 {
			want.Name = string(text[:64])
		}
		h, bad := b.listener(i, link, want, next, old)
		if bad != nil {
			return nil, bad
		}
		path.Hops[i] = h
		if i > 0 {
			addr, ok := b.address(link.Server, link.Address, false)
			if !ok {
				return nil, fault(409, "hop_address_required")
			}
			path.Hops[i].Address = addr.ID
			next, host, port = link.Server, addr.Host, addr.Port(h.Port)
		} else {
			path.ClientPort = client.Port(h.Port)
		}
	}
	b.paths[id] = path
	return &path, nil
}
func (b *pathBuilder) listener(index int, link workflow.Link, want model.Rule, next string, old *workflow.Path) (workflow.Hop, *planFault) {
	id := link.Server
	var zero workflow.Hop
	a, g := b.alloc[id], b.grants[id]
	if link.Rule != "" {
		var found bool
		for _, r := range a.used {
			if link.Rule == r.ID && g.Sees(r.ID) {
				if want.ListenPort > 0 && want.ListenPort != r.ListenPort {
					return zero, fault(409, "binding_mismatch")
				}
				want.ListenPort = r.ListenPort
				found = true
				break
			}
		}
		if !found {
			return zero, fault(404, "rule_not_found")
		}
	}
	was := ""
	if old != nil {
		for _, h := range old.Hops {
			if h.Server == id {
				was = h.Rule
				if want.ListenPort == 0 && link.Start == 0 {
					want.ListenPort = h.Port
				}
			}
		}
	}
	if want.ListenPort == 0 && index > 0 && link.Start == 0 {
		// Reuse the lowest numbered exact match, never a nondeterministic map
		// iteration result, and never an unauthorized listener.
		for num, r := range a.used {
			test := want
			test.ListenPort = num
			if !sameEndpoint(test, r) || !synthetic(r.ID) && (!g.Sees(r.ID) || !b.c.Decide(b.p.Application, g, "reuse", r, next).Allowed()) {
				continue
			}
			if want.ListenPort == 0 || num < want.ListenPort {
				want.ListenPort = num
			}
		}
	}
	if want.ListenPort == 0 {
		if len(a.profile.Ports) == 0 {
			return zero, fault(409, "no_port_pool")
		}
		if !g.CanAct("create", false) {
			return zero, fault(403, "scope_denied")
		}
		if len(g.Policies) > 0 {
			a.candidate = func(r model.Rule) bool { return b.c.Decide(b.p.Application, g, "create", r, next).Allowed() }
		}
		ports, ok := a.block(want, link.Start, 1, link.Step)
		if !ok {
			return zero, fault(409, "ports_exhausted")
		}
		want.ListenPort = ports[0]
	}
	port := want.ListenPort
	if why := b.c.CheckEndpoint(g, want, next); why != "" {
		return zero, fault(403, why)
	}
	r, exists := a.used[port]
	if why := a.conflict(want, r.ID); why != "" {
		return zero, fault(409, why)
	}
	if _, err := ops.NormalizeExternal(*ops.External(want)); err != nil {
		return zero, fault(400, "invalid_hop")
	}
	var ref, fp string
	switch {
	case !exists:
		if bad := b.decide(b.c.Decide(b.p.Application, g, "create", want, next)); bad != nil {
			return zero, bad
		}
		ref = "@" + strconv.Itoa(len(b.batches[id]))
		b.batches[id] = append(b.batches[id], ops.RuleEdit{Action: "create", Rule: ops.External(want)})
		want.ID = ref
		a.used[port] = want
	case sameEndpoint(want, r):
		if !synthetic(r.ID) {
			base := r
			if prev, ok := b.modified[workflow.Key(id, r.ID)]; ok {
				base = prev
			}
			if !g.Sees(base.ID) {
				return zero, fault(403, "resource_denied")
			}
			if bad := b.decide(b.c.Decide(b.p.Application, g, "reuse", base, b.c.Next(g, base))); bad != nil {
				return zero, bad
			}
		}
		if bad := b.decide(b.c.Endpoint(g, "reuse", want, next)); bad != nil {
			return zero, bad
		}
		ref, fp = r.ID, workflow.Fingerprint(r)
		b.plan.Reused++
	default:
		o, owned := b.c.OwnerOf(id, r)
		if synthetic(r.ID) || was != r.ID || !owned || !o.PathManaged || !g.Sees(r.ID) {
			return zero, fault(409, "listener_conflict")
		}
		refs := b.c.References(id, r.ID)
		if len(refs) > 1 {
			for _, ref := range refs {
				if !b.edited[ref] {
					return zero, fault(409, "shared_rule_in_use")
				}
			}
			b.plan.Impact = append(b.plan.Impact, refs...)
		}
		want.Name = r.Name
		e := ops.RuleEdit{Action: "update", ID: r.ID, Rule: ops.External(want)}
		toggled := r
		toggled.Enabled = want.Enabled
		if sameEndpoint(toggled, want) {
			action := "disable"
			if want.Enabled {
				action = "enable"
			}
			if bad := b.decide(b.c.Decide(b.p.Application, g, action, r, next)); bad != nil {
				return zero, bad
			}
			e = ops.RuleEdit{Action: action, ID: r.ID}
		} else if bad := b.decide(b.c.Replace(b.p.Application, g, r, want, next)); bad != nil {
			return zero, bad
		}
		b.batches[id] = append(b.batches[id], e)
		b.modified[workflow.Key(id, r.ID)] = r
		a.used[port] = desired(r, e)
		ref, fp = r.ID, workflow.Fingerprint(a.used[port])
	}
	return workflow.Hop{Server: id, Rule: ref, Listen: want.ListenAddr, Port: port, Host: want.RemoteHost, Remote: want.RemotePort, Fingerprint: fp}, nil
}

func (b *planBuilder) paths(changes []workflow.PathEdit) *planFault {
	x := pathBuilder{planBuilder: b, edited: map[string]bool{}, modified: map[string]model.Rule{}, edges: map[string]map[string]bool{}, paths: map[string]workflow.Path{}}
	for id, p := range b.c.Paths {
		x.paths[id] = p
	}
	old := make([]*workflow.Path, len(changes))
	for i, v := range changes {
		prior, bad := x.prior(v)
		if bad != nil {
			return bad
		}
		if prior != nil {
			old[i] = prior
			x.edited[prior.ID] = true
			delete(x.paths, prior.ID)
		}
	}
	for i, v := range changes {
		path, bad := x.bind(i, v, old[i])
		if bad != nil {
			return bad
		}
		b.plan.Bindings = append(b.plan.Bindings, workflow.BindingChange{Action: v.Action, Before: old[i], After: path})
	}
	if len(x.paths) > workflow.MaxPaths {
		return fault(409, "path_limit")
	}
	if err := b.c.CheckRouting(b.plan.Bindings, nil); err != nil {
		return fault(409, err.Error())
	}
	refs := map[string]int{}
	totals := map[string]int{}
	entries := map[string]bool{}
	for _, p := range x.paths {
		for i, h := range p.Hops {
			key := workflow.Key(h.Server, h.Rule)
			refs[key]++
			if p.App == b.p.ID && p.Tenant == b.p.Tenant {
				totals[h.Server]++
			}
			if i == 0 {
				entry := h.Server + "/" + p.ClientHost + "/" + strconv.Itoa(p.ClientPort)
				if entries[entry] {
					return fault(409, "client_port_conflict")
				}
				entries[entry] = true
			}
			if _, changed := x.modified[key]; changed && h.Fingerprint != workflow.Fingerprint(b.alloc[h.Server].used[h.Port]) {
				return fault(409, "shared_rule_in_use")
			}

		}
	}
	// Only orphaned, unmodified rules originally provisioned by this path
	// system are eligible. Manual rules are never removed by deleting a path.
	seen := map[string]bool{}
	for i, prior := range old {
		if prior == nil || changes[i].Action == "detach" {
			continue
		}
		for j, h := range prior.Hops {
			key := workflow.Key(h.Server, h.Rule)
			if seen[key] || refs[key] > 0 {
				continue
			}
			seen[key] = true
			g := b.grants[h.Server]
			rule, found := b.alloc[h.Server].used[h.Port]
			o, ok := b.c.OwnerOf(h.Server, rule)
			if !found || !ok || !o.PathManaged || o.App != b.p.ID {
				continue
			}
			next := ""
			if j+1 < len(prior.Hops) {
				next = prior.Hops[j+1].Server
			}
			if bad := x.decide(b.c.Decide(b.p.Application, g, "delete", rule, next)); bad != nil {
				return bad
			}
			id := h.Server
			b.batches[id] = append(b.batches[id], ops.RuleEdit{Action: "delete", ID: rule.ID})
		}
	}
	for id, g := range b.grants {
		if g.MaxPaths > 0 && totals[id] > g.MaxPaths {
			return fault(403, "path_limit")
		}
		if g.MaxRules > 0 {
			count := len(g.Owned)
			for _, e := range b.batches[id] {
				if e.Action == "create" {
					count++
				} else if e.Action == "delete" && g.Owned[e.ID] {
					count--
				}
			}
			if count > g.MaxRules {
				return fault(403, "rule_limit")
			}
		}
	}
	sort.Strings(b.plan.Impact)
	b.plan.Impact = slices.Compact(b.plan.Impact)
	return x.sequence()
}
