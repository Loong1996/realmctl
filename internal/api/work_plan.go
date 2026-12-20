package api

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"sort"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

type planFault struct {
	Status int
	Code   string
}

func fault(status int, code string) *planFault { return &planFault{status, code} }

func canonicalIntent(in *workflow.Intent, l workflow.Limits) *planFault {
	if (len(in.Paths) == 0) == (len(in.Rules) == 0) {
		return fault(400, "choose_rules_or_paths")
	}
	if len(in.Rules) > l.MaxServers || len(in.Paths) > l.MaxPaths {
		return fault(413, "batch_limit")
	}
	seen := map[string]bool{}
	cost := 0
	for i, group := range in.Rules {
		if !integration.ServerID.MatchString(group.Server) || seen[group.Server] {
			return fault(400, "invalid_server")
		}
		seen[group.Server] = true
		cost += len(group.Changes)
		if cost > l.MaxActions {
			return fault(413, "batch_limit")
		}
		b, ok := canonicalBatch(ops.RuleEdits{Changes: group.Changes})
		if !ok {
			return fault(400, "invalid_changes")
		}
		in.Rules[i].Changes = b.Changes
	}
	sort.Slice(in.Rules, func(i, j int) bool { return in.Rules[i].Server < in.Rules[j].Server })
	for i := range in.Paths {
		x := &in.Paths[i]
		if x.Action == "create" {
			if x.ID != "" {
				return fault(400, "invalid_path_id")
			}
		} else {
			if !integration.ObjectID.MatchString(x.ID) || seen[x.ID] {
				return fault(400, "invalid_path_id")
			}
			seen[x.ID] = true
		}
		switch x.Action {
		case "detach", "delete":
			if x.Spec != nil {
				return fault(400, "invalid_path")
			}
			continue
		case "create", "update":
		default:
			return fault(400, "invalid_path_action")
		}
		q := x.Spec
		if q == nil || len(q.Hops) == 0 || len(q.Hops) > workflow.MaxHops || q.Enabled == nil || !q.TCP && !q.UDP || q.Port < 1 || q.Port > 65535 || q.Priority < 0 || q.Priority > 65535 {
			return fault(400, "invalid_path")
		}
		q.Name = strings.TrimSpace(q.Name)
		q.Group = strings.TrimSpace(q.Group)
		q.External = strings.TrimSpace(q.External)
		if q.Name == "" || !workflow.ValidText(q.Name, 80) || !workflow.ValidText(q.External, 128) || !workflow.ValidText(q.Group, 64) {
			return fault(400, "invalid_path")
		}
		host, e := ops.BusinessHost(q.Host)
		if e != nil {
			return fault(400, "invalid_target")
		}
		q.Host = host
		nodes := map[string]bool{}
		for i, h := range q.Hops {
			if !integration.ServerID.MatchString(h.Server) || h.Rule != "" && !integration.RuleID.MatchString(h.Rule) || h.Port < 0 || h.Port > 65535 || h.Start < 0 || h.Start > 65535 || h.Step < 0 || h.Step > 65535 || h.Port > 0 && (h.Start > 0 || h.Step > 0) {
				return fault(400, "invalid_hop")
			}
			if nodes[h.Server] {
				return fault(409, "routing_loop")
			}
			nodes[h.Server] = true
			ip := net.ParseIP(h.Listen)
			if ip == nil || ip.IsMulticast() {
				return fault(400, "invalid_listener")
			}
			q.Hops[i].Listen = ip.String()
		}
	}
	return nil
}
func identity(p integration.Principal) workflow.Identity {
	scopes := slices.Clone(p.Scopes)
	sort.Strings(scopes)
	return workflow.Identity{App: p.ID, Tenant: p.Tenant, Subject: p.Subject, Generation: p.Generation, Source: p.Source, Scopes: scopes, Family: p.Family, UserVersion: p.UserVersion}
}

type plannedBatch struct {
	server  string
	changes []ops.RuleEdit
}

type planBuilder struct {
	ctx     context.Context
	s       *Server
	p       integration.Principal
	c       workflow.Catalog
	limits  workflow.Limits
	exclude string
	plan    workflow.Plan
	nodes   map[string]NodeSummary
	peers   map[string]model.LinkedServer
	alloc   map[string]allocator
	grants  map[string]integration.Grant
	batches map[string][]ops.RuleEdit
	order   []plannedBatch
}

func (b *planBuilder) node(id string) *planFault {
	if _, ok := b.nodes[id]; ok {
		return nil
	}
	if len(b.nodes) >= b.limits.MaxServers {
		return fault(413, "server_limit")
	}
	g, ok := b.p.Grant(id)
	if !ok || !b.c.Enabled(g) {
		return fault(403, "server_denied")
	}
	n, peer, code := b.s.loadNode(b.ctx, id)
	if code != 200 {
		return fault(code, "server_unavailable")
	}
	if n.Role != "manage" {
		return fault(403, "node_read_only")
	}
	if !n.SupportsTransactions {
		return fault(409, "upgrade_required")
	}
	b.nodes[id] = n
	b.peers[id] = peer
	b.grants[id] = scoped(b.c, b.p, g, n)
	b.alloc[id] = newAllocator(n, g, b.c.Profiles[id], b.s.flows.Held(id, b.exclude, time.Now()))
	b.plan.Pins = append(b.plan.Pins, workflow.Pin{Server: id, Revision: n.Revision, Profile: workflow.Hash(b.c.Profiles[id])})
	return nil
}
func (b *planBuilder) rules(group workflow.RuleGroup) *planFault {
	id := group.Server
	if bad := b.node(id); bad != nil {
		return bad
	}
	decision := batchDecision(b.c, b.p, b.grants[id], b.nodes[id], ops.RuleEdits{Changes: group.Changes}, false)
	if !decision.Allowed() {
		return fault(403, decision.Reason)
	}
	b.plan.Decision = b.plan.Decision.Combine(decision)
	a := b.alloc[id]
	for _, e := range group.Changes {
		if e.Rule == nil {
			continue
		}
		if a.reserved[e.Rule.ListenPort] {
			return fault(409, "port_held")
		}
	}
	b.order = append(b.order, plannedBatch{id, group.Changes})
	b.batches[id] = group.Changes
	return nil
}
func (b *planBuilder) finish() *planFault {
	sort.Slice(b.plan.Pins, func(i, j int) bool { return b.plan.Pins[i].Server < b.plan.Pins[j].Server })
	for _, group := range b.order {
		id := group.server
		batch := ops.RuleEdits{Changes: group.changes}
		if len(batch.Changes) == 0 {
			continue
		}
		if b.plan.Actions+len(batch.Changes) > b.limits.MaxActions {
			return fault(413, "action_limit")
		}
		if !batch.Valid() {
			return fault(409, "conflicting_edits")
		}
		n := b.nodes[id]
		rows := ruleMap(n)
		step := workflow.Step{Server: id, Revision: n.Revision, Batch: batch}
		affected := map[string]bool{}
		for _, e := range batch.Changes {
			if e.ID != "" && (e.Action == "update" || e.Action == "delete") {
				affected[e.ID] = true
			}
		}
		busy := map[int]bool{}
		for _, r := range n.Rules {
			if !affected[r.ID] {
				busy[r.ListenPort] = true
			}
		}
		for _, e := range batch.Changes {
			step.Before = append(step.Before, rows[e.ID])
			if e.Rule != nil {
				port := e.Rule.ListenPort
				if busy[port] {
					return fault(409, "listener_conflict")
				}
				if slices.Contains(n.Reserved, port) {
					return fault(409, "reserved_port")
				}
				busy[port] = true
				if port != rows[e.ID].ListenPort {
					b.plan.Claims = append(b.plan.Claims, workflow.Claim{Server: id, Port: port})
				}
			}
		}
		b.plan.Steps = append(b.plan.Steps, step)
		b.plan.Actions += len(batch.Changes)
	}
	if b.plan.Actions+len(b.plan.Bindings) == 0 {
		return fault(400, "no_changes")
	}
	// No device is even sent a preview until every hop is authorized.
	for _, step := range b.plan.Steps {
		tx := ruleTransaction{ID: integration.Random(16), Preview: true, Batch: step.Batch}
		_, status := b.s.deviceTx(b.ctx, b.p, step.Server, b.peers[step.Server], tx, step.Revision)
		if status != 200 {
			return fault(statusFor(status), publicError(status, true))
		}
	}
	return nil
}
func (s *Server) deviceTx(ctx context.Context, p integration.Principal, id string, peer model.LinkedServer, tx ruleTransaction, revision string) (model.RuleReceipt, int) {
	var result model.RuleReceipt
	var status int
	ctx = appContext(ctx, p)
	if id == "local" {
		result, status = s.commitRules(ctx, tx, revision, model.Change{By: appActor(p), Action: "应用变更计划"})
	} else {
		raw, _ := json.Marshal(tx)
		code, body, err := s.Peers.ApplyRules(ctx, peer, raw, revision)
		status = code
		if err != nil || code == 200 && json.Unmarshal(body, &result) != nil {
			status = 502
		}
		if !tx.Preview {
			s.fleetCache.invalidate(id)
		}
	}
	if status == 200 && !validTargetResult(result, tx.ID, tx.Batch, tx.Preview) {
		status = 502
	}
	return result, status
}
func (s *Server) compile(ctx context.Context, p integration.Principal, in workflow.Intent, exclude string) (workflow.Job, *planFault) {
	var j workflow.Job
	l := s.flows.Limits()
	if problem := canonicalIntent(&in, l); problem != nil {
		return j, problem
	}
	b := &planBuilder{
		ctx: ctx, s: s, p: p, c: s.flows.Read(), limits: l, exclude: exclude,
		nodes: map[string]NodeSummary{}, peers: map[string]model.LinkedServer{},
		grants: map[string]integration.Grant{}, alloc: map[string]allocator{},
		batches: map[string][]ops.RuleEdit{},
	}
	for _, group := range in.Rules {
		if bad := b.rules(group); bad != nil {
			return j, bad
		}
	}
	if len(in.Paths) > 0 {
		if bad := b.paths(in.Paths); bad != nil {
			return j, bad
		}
	}
	if bad := b.finish(); bad != nil {
		return j, bad
	}
	j = workflow.Job{
		Summary: workflow.Summary{
			App: p.ID, Tenant: p.Tenant, Subject: p.Subject, Source: p.Source,
			Actions: b.plan.Actions, PathCount: len(in.Paths), Approval: b.plan.Decision.Mode == integration.Request,
		},
		Identity: identity(p), Intent: in, Plan: b.plan, IntentHash: workflow.Hash(in),
	}
	for _, pin := range b.plan.Pins {
		j.Servers = append(j.Servers, pin.Server)
	}
	for _, edit := range b.plan.Bindings {
		v := edit.After
		if v == nil {
			v = edit.Before
		}
		j.Paths = append(j.Paths, v.ID)
	}
	j.Baseline = workflow.Hash([]any{j.Identity, j.Intent, j.Plan})
	return j, nil
}
