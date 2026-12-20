package api

import (
	"slices"
	"strings"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/workflow"
)

var workEvents = []string{
	"path.created", "path.changed", "path.deleted", "path.down", "path.up", "path.degraded", "path.drift", "path.paused",
	"proposal.submitted", "proposal.approved", "proposal.rejected", "proposal.cancelled", "proposal.expired",
	"execution.success", "execution.failed", "execution.partial", "execution.conflict", "execution.outcome_unknown", "execution.rolled_back", "execution.rollback_failed",
	"grant.expiring", "capacity.warning", "quota.warning", "quota.paused",
}

func eventScope(kind string) string {
	switch {
	case kind == "path.created" || kind == "path.changed" || kind == "path.deleted":
		return "paths:read"
	case strings.HasPrefix(kind, "path."):
		return "health:read"
	case strings.HasPrefix(kind, "proposal."):
		return "proposals:read"
	case strings.HasPrefix(kind, "execution."):
		return "rules:read"
	case strings.HasPrefix(kind, "quota.") || strings.HasPrefix(kind, "alert."):
		return "alerts:read"
	case kind == "rules.changed":
		return "rules:read"
	}
	return "events:read"
}

type eventWatch struct {
	Generation string
	Until      time.Time
}

type eventWindow struct {
	watches map[string]eventWatch
	mu      sync.Mutex
	epoch   string
	entries []integration.Delivery
	last    map[string]time.Time
}

func (a *eventWindow) remember(d integration.Delivery) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.last == nil {
		a.last = map[string]time.Time{}
	}
	event := d.Event
	id := event.AppID + "/" + event.Type + "/" + event.Resource + "/" + event.Server
	cooldown := 10 * time.Second
	if event.Type == "grant.expiring" {
		cooldown = 6 * time.Hour
	}
	if event.Type == "capacity.warning" {
		cooldown = 10 * time.Minute
	}
	if since, ok := a.last[id]; ok && event.Time.Sub(since) < cooldown {
		return false
	}
	if len(a.last) >= 8192 {
		for k, t := range a.last {
			if event.Time.Sub(t) > 6*time.Hour {
				delete(a.last, k)
			}
		}
		if len(a.last) >= 8192 {
			for k := range a.last {
				delete(a.last, k)
				break
			}
		}
	}
	// Keep event fan-out bounded, including rejections and bursty updates.
	recent, total, oldest := 0, 0, -1
	for i := len(a.entries) - 1; i >= 0; i-- {
		item := a.entries[i].Event
		if item.AppID == event.AppID {
			total++
			oldest = i
			if event.Time.Sub(item.Time) < time.Minute {
				recent++
			}
		}
	}
	if recent >= 60 {
		return false
	}
	if total >= 256 {
		a.entries = slices.Delete(a.entries, oldest, oldest+1)
	}
	if len(a.entries) >= 4096 {
		a.entries = slices.Delete(a.entries, 0, 1)
	}
	a.last[id] = event.Time
	a.entries = append(a.entries, d)
	return true
}
func allowedEvent(c workflow.Catalog, p integration.Principal, d integration.Delivery) bool {
	e := d.Event
	if e.AppID != p.ID || e.Tenant != "" && e.Tenant != p.Tenant || p.Paused || !p.Expires.After(time.Now()) || d.Authority != "" && d.Authority != p.Generation {
		return false
	}
	if e.Type == "test" {
		return true
	}
	scope := eventScope(e.Type)
	if d.Boundary != "" && p.Source == "oauth" && d.Boundary != workflow.Hash(identity(p)) {
		return false
	}
	if strings.HasPrefix(e.Type, "path.") {
		// A queued event can outlive a binding or a transfer. Recheck the
		// full live projection, not just this application's server scopes.
		if row, exists := c.Paths[e.Resource]; exists {
			if !pathsAuthorized(p, c, row, scope) {
				return false
			}
		} else if e.Type != "path.deleted" {
			return false
		}
	}
	nodes := d.Servers
	if len(nodes) == 0 && e.Server != "" {
		nodes = []string{e.Server}
	}
	if !slices.Contains(p.Scopes, "events:read") || !slices.Contains(p.Scopes, scope) {
		return false
	}
	for _, id := range nodes {
		g, ok := p.Grant(id)
		if !ok || !c.Enabled(g) || !g.Has("events:read") || !g.Has(scope) {
			return false
		}
		if strings.HasPrefix(e.Type, "path.") && len(g.Paths) > 0 && !slices.Contains(g.Paths, e.Resource) {
			return false
		}
		if d.Proposal && !g.Has("proposals:read") {
			return false
		}
		if d.Path && !g.Has("paths:read") {
			return false
		}
	}
	return true
}
func (s *Server) recentEvents(p integration.Principal, since time.Time) []integration.Event {
	s.feed.mu.Lock()
	defer s.feed.mu.Unlock()
	c := s.flows.Read()
	rows := []integration.Event{}
	for i := len(s.feed.entries) - 1; i >= 0; i-- {
		d := s.feed.entries[i]
		if d.Event.Time.After(since) && allowedEvent(c, p, d) {
			rows = append(rows, d.Event)
		}
	}
	return rows
}

type notice struct {
	app, kind, resource, version, status string
	servers                              []string
	proposal, path                       bool
	route                                *workflow.Path
	generation, boundary                 string
}

func (s *Server) publishEvent(app, kind, resource, version, status string, servers []string, proposal, path bool) {
	s.publishNotices([]notice{{app: app, kind: kind, resource: resource, version: version, status: status, servers: servers, proposal: proposal, path: path}})
}

// A batch can affect many routes and explicit, read-only observers. Feed
// the bounded in-memory window first, then persist all webhook deliveries
// in one registry update. No originating app identity goes to an observer.
func (s *Server) publishNotices(changes []notice) {
	c := s.flows.Read()
	now := time.Now().UTC()
	var deliveries []integration.Delivery
	for _, a := range s.apps.Read().Apps {
		if a.Paused || !a.Expires.After(now) {
			continue
		}
		var viewer integration.Principal
		for _, n := range changes {
			if n.route == nil {
				if a.ID != n.app || n.generation != "" && a.Generation != n.generation {
					continue
				}
			} else if a.Tenant != n.route.Tenant {
				continue
			}
			if viewer.ID == "" {
				viewer = integration.Principal{Entry: a, Scopes: a.Scopes()}
				if !slices.Contains(viewer.Scopes, "events:read") {
					break
				}
			}
			if n.route != nil && a.ID != n.route.App && !pathsAuthorized(viewer, c, *n.route, eventScope(n.kind)) {
				continue
			}
			e := integration.Event{ID: integration.Random(16), Time: now, AppID: a.ID, Tenant: a.Tenant, Type: n.kind, Resource: n.resource, Revision: n.version, Status: n.status}
			if len(n.servers) > 0 {
				e.Server = n.servers[0]
			}
			d := integration.Delivery{Event: e, Servers: n.servers, Generation: a.HookKeyID, Authority: a.Generation, Boundary: n.boundary, Next: now, Proposal: n.proposal, Path: n.path}
			if !allowedEvent(c, viewer, d) || !s.feed.remember(d) {
				continue
			}
			if a.Hook != "" && slices.Contains(a.HookEvents, n.kind) && len(deliveries) < integration.MaxDeliveries {
				deliveries = append(deliveries, d)
			}
		}
	}
	if len(deliveries) == 0 {
		return
	}
	_ = s.apps.Update(func(st *integration.State) error {
		before := len(st.Deliveries)
		for _, d := range deliveries {
			a, ok := st.Apps[d.Event.AppID]
			if !ok || a.Generation != d.Authority || a.HookKeyID != d.Generation || a.Paused || !roomForDelivery(st, a.ID) {
				continue
			}
			st.Deliveries = append(st.Deliveries, d)
		}
		if before == len(st.Deliveries) {
			return integration.ErrSkip
		}
		return nil
	})
}
func roomForDelivery(st *integration.State, id string) bool {
	if len(st.Deliveries) >= integration.MaxDeliveries {
		return false
	}
	count := 0
	for _, d := range st.Deliveries {
		if d.Event.AppID == id {
			count++
		}
	}
	return count < 128
}
func (s *Server) jobNotifications(j workflow.Job) {
	kind := "execution." + j.Status
	switch j.Status {
	case "pending":
		kind = "proposal.submitted"
	case "approved", "expired", "rejected", "cancelled":
		if !j.Approval {
			return
		}
		kind = "proposal." + j.Status
	case "success", "failed", "conflict", "partial", "outcome_unknown", "rolled_back", "rollback_failed":
	default:
		return
	}
	if j.Identity.Generation == "" && j.Status == "expired" {
		// Sweep notifications initially carry only the bounded summary.
		stored, err := s.flows.Get(j.ID)
		if err != nil {
			return
		}
		j.Identity = stored.Identity
	}
	changes := []notice{{app: j.App, kind: kind, resource: j.ID, version: j.Revision, status: j.Status, servers: j.Servers, proposal: j.Approval, path: j.PathCount > 0, generation: j.Identity.Generation, boundary: j.Boundary()}}
	if j.Status == "success" {
		for _, change := range j.Plan.Bindings {
			p := change.After
			event := "path.changed"
			if p == nil {
				event = "path.deleted"
				p = change.Before
			} else if change.Before == nil {
				event = "path.created"
			}
			changes = append(changes, notice{kind: event, resource: p.ID, version: p.Revision, status: change.Action, servers: pathServers(*p), path: true, route: p})
		}
	}
	s.publishNotices(changes)
}
func pathServers(p workflow.Path) []string {
	var ids []string
	for _, h := range p.Hops {
		ids = append(ids, h.Server)
	}
	return ids
}
func (s *Server) healthEvent(p workflow.Path, m workflow.Sample) {
	if slices.Contains([]string{"up", "down", "drift", "degraded", "paused"}, m.State) {
		s.publishNotices([]notice{{kind: "path." + m.State, resource: p.ID, version: p.Revision, status: m.State, servers: pathServers(p), path: true, route: &p}})
	}
}
func (s *Server) expiringEvents(now time.Time) {
	for _, a := range s.apps.Read().Apps {
		if a.Expires.After(now) && a.Expires.Sub(now) <= 7*24*time.Hour {
			s.publishEvent(a.ID, "grant.expiring", a.ID, workflow.Hash(a.Expires), "expiring", nil, false, false)
		}
	}
}

// Refresh device observations only for active pollers/streams and registered
// device hooks. An idle app or a path-only hook must not keep SSH sessions hot.
func (a *eventWindow) watch(p integration.Principal, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.watches == nil {
		a.watches = map[string]eventWatch{}
	}
	for k, w := range a.watches {
		if !now.Before(w.Until) {
			delete(a.watches, k)
		}
	}
	if _, exists := a.watches[p.ID]; !exists && len(a.watches) >= 256 {
		return
	}
	a.watches[p.ID] = eventWatch{Generation: p.Generation, Until: now.Add(90 * time.Second)}
}
func (a *eventWindow) watching(app integration.Entry, now time.Time) bool {
	if app.Hook != "" {
		for _, event := range app.HookEvents {
			if strings.HasPrefix(event, "server.") || strings.HasPrefix(event, "rules.") || strings.HasPrefix(event, "alert.") || strings.HasPrefix(event, "quota.") {
				return true
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	w := a.watches[app.ID]
	return w.Generation == app.Generation && w.Until.After(now)
}
