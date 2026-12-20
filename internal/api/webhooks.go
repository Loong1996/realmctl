package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

// MonitorIntegrations is owned by serve, so closing the Web UI cannot stop
// callbacks. No network activity is scheduled unless the owner registers it.
func (s *Server) MonitorIntegrations(ctx context.Context) {
	var wg sync.WaitGroup
	for _, fn := range []func(context.Context){s.observeLoop, s.deliveryLoop, s.connectorLoop, s.workLoop, s.healthLoop, s.maintenance} {
		wg.Add(1)
		go func(fn func(context.Context)) { defer wg.Done(); fn(ctx) }(fn)
	}
	wg.Wait()
	s.portal.client.CloseIdleConnections()
}
func (s *Server) observeLoop(ctx context.Context) {
	tick := time.NewTicker(8 * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		s.observeHooks(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func (s *Server) observeHooks(ctx context.Context) {
	state := s.apps.Read()
	if s.apps.Err() != nil || s.flows.Err() != nil || len(state.Apps) == 0 {
		return
	}
	catalog := s.flows.Read()
	users := s.Engine.Store.Snapshot()
	watched := map[string]bool{}
	ids := map[string]bool{}
	now := time.Now().UTC()
	for _, a := range state.Apps {
		if a.Paused || !a.Expires.After(now) || !s.feed.watching(a, now) || !a.SubjectValid(users) {
			continue
		}
		watched[a.ID] = true
		for _, g := range a.Grants {
			if g.Has("events:read") && catalog.Enabled(g) {
				ids[g.Server] = true
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	viewer := account{model.Operator{Role: "manage"}}
	for id := range ids {
		viewer.Servers = append(viewer.Servers, id)
	}
	f := s.fleetView(ctx, viewer, false)
	if ctx.Err() != nil {
		return
	}
	type observed struct {
		app    integration.Entry
		server string
		info   integration.Observation
	}
	var changes []observed
	for _, a := range state.Apps {
		if !watched[a.ID] {
			continue
		}
		p := integration.Principal{Entry: a, Scopes: a.Scopes()}
		for _, n := range f.Servers {
			g, ok := p.Grant(n.ID)
			if !ok || !g.Has("events:read") || !s.flows.Read().Enabled(g) {
				continue
			}
			g = scoped(s.flows.Read(), p, g, n.NodeSummary)
			obs := integration.Observation{Online: n.Online, Running: n.Online && n.RealmRunning}
			if g.Has("alerts:read") {
				obs.Alert = alertKind(n, g, p)
				obs.Quota = quotaSignal(n, g, p)
			}
			key := a.ID + "/" + n.ID
			old, exists := state.Observed[key]
			if n.Online && g.Has("rules:read") {
				obs.Revision = visibleVersion(p, g, n.NodeSummary)
			} else if !n.Online {
				obs.Revision = old.Revision
			}
			if !exists || obs != old {
				changes = append(changes, observed{a, n.ID, obs})
			}
		}
	}
	if len(changes) == 0 {
		return
	}
	_ = s.apps.Update(func(st *integration.State) error {
		for _, c := range changes {
			app, ok := st.Apps[c.app.ID]
			if !ok || app.Generation != c.app.Generation || app.HookKeyID != c.app.HookKeyID || !app.Expires.After(time.Now()) {
				continue
			}
			key := app.ID + "/" + c.server
			old, exists := st.Observed[key]
			o := c.info
			events := []integration.Event{}
			queue := func(kind string) {
				if !slices.Contains(app.HookEvents, kind) && !s.feed.watching(app, now) {
					return
				}
				e := integration.Event{ID: integration.Random(16), Type: kind, Time: now, AppID: app.ID, Server: c.server}
				switch kind {
				case "server.online", "server.offline":
					e.Online = &o.Online
				case "server.status":
					e.Running = &o.Running
				case "rules.changed":
					e.Revision = o.Revision
				default:
					e.Alert = o.Alert
				}
				events = append(events, e)
			}
			if exists && old.Online != o.Online || !exists && !o.Online {
				if o.Online {
					queue("server.online")
				} else {
					queue("server.offline")
				}
			}
			if exists && old.Online && o.Online && old.Running != o.Running {
				queue("server.status")
			}
			if exists && o.Online && old.Revision != "" && old.Revision != o.Revision {
				queue("rules.changed")
			}
			if old.Quota != o.Quota && o.Quota != "" {
				queue("quota." + o.Quota)
			}
			if old.Alert != o.Alert {
				if o.Alert == "" {
					queue("alert.resolved")
				} else {
					queue("alert.raised")
				}
			}
			for _, event := range events {
				event.Tenant, event.Resource = app.Tenant, c.server
				event.Revision = workflow.Hash(o)
				if event.Type == "rules.changed" {
					event.Revision = o.Revision
				}
				if event.Type == "quota.paused" || event.Type == "quota.warning" {
					event.Status = o.Quota
					event.Alert = ""
				} else if event.Alert != "" {
					event.Status = event.Alert
				} else if !o.Online {
					event.Status = "offline"
				} else {
					event.Status = "online"
				}
				d := integration.Delivery{Event: event, Generation: app.HookKeyID, Next: now, Authority: app.Generation}
				if allowedEvent(catalog, integration.Principal{Entry: app, Scopes: app.Scopes()}, d) && s.feed.remember(d) && app.Hook != "" && slices.Contains(app.HookEvents, event.Type) && roomForDelivery(st, app.ID) {
					st.Deliveries = append(st.Deliveries, d)
				}
			}
			st.Observed[key] = o
		}
		return nil
	})
}
func (s *Server) deliveryLoop(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		due := []integration.Delivery{}
		active := map[string]bool{}
		now := time.Now()
		for _, d := range s.apps.Read().Deliveries {
			if d.Failed || d.Next.After(now) || active[d.Event.AppID] || !d.Event.Time.Add(integration.Retention).After(now) {
				continue
			}
			active[d.Event.AppID] = true
			due = append(due, d)
			if len(due) == 8 {
				break
			}
		}
		var wg sync.WaitGroup
		for _, d := range due {
			wg.Add(1)
			go func(job integration.Delivery) { defer wg.Done(); s.deliver(ctx, job) }(d)
		}
		wg.Wait()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func signedRequest(ctx context.Context, destination, secret, id string, payload []byte) (*http.Request, error) {
	if !integration.ValidDestination(destination) {
		return nil, integration.ErrGrant
	}
	req, err := http.NewRequestWithContext(ctx, "POST", destination, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "realmctl/v1")
	req.Header.Set("X-Realmctl-Delivery", id)
	req.Header.Set("X-Realmctl-Timestamp", ts)
	req.Header.Set("X-Realmctl-Signature", integration.Signature(secret, ts+"."+id+".", payload))
	return req, nil
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
func (s *Server) deliver(parent context.Context, d integration.Delivery) {
	event := d.Event
	invalidated := s.portal.signal(event.AppID)
	st := s.apps.Read()
	a, ok := st.Apps[event.AppID]
	if !ok || a.Paused || !a.Expires.After(time.Now()) || a.HookKeyID != d.Generation || a.Hook == "" || d.Failed || !event.Time.Add(integration.Retention).After(time.Now()) {
		return
	}
	// A change to app permissions clears queued events, even if it keeps the
	// webhook URL and secret. Recheck membership after taking a worker slot.
	current := slices.ContainsFunc(st.Deliveries, func(job integration.Delivery) bool {
		return job.Event.ID == event.ID && job.Event.AppID == a.ID && job.Generation == a.HookKeyID &&
			job.Attempt == d.Attempt && !job.Failed
	})
	if !current {
		return
	}
	if event.Type != "test" && (!slices.Contains(a.HookEvents, event.Type) || !allowedEvent(s.flows.Read(), integration.Principal{Entry: a, Scopes: a.Scopes()}, d)) {
		return
	}
	data, _ := json.Marshal(event)
	ctx, cancel := context.WithDeadline(parent, minTime(time.Now().Add(10*time.Second), a.Expires))
	defer cancel()
	go func() {
		select {
		case <-invalidated:
			cancel()
		case <-ctx.Done():
		}
	}()
	req, err := signedRequest(ctx, a.Hook, a.HookSecret, event.ID, data)
	status := 0
	if err == nil {
		res, e := s.portal.client.Do(req)
		if e == nil {
			status = res.StatusCode
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 8192))
			res.Body.Close()
		}
	}
	if parent.Err() != nil {
		return
	}
	outcome := "delivered"
	err = s.apps.Update(func(st *integration.State) error {
		for i, job := range st.Deliveries {
			if job.Event.ID != event.ID || job.Generation != d.Generation {
				continue
			}
			if status >= 200 && status < 300 {
				st.Deliveries = slices.Delete(st.Deliveries, i, i+1)
			} else {
				job.Attempt++
				job.Failed = job.Attempt >= 8
				job.Next = time.Now().UTC().Add(5 * time.Second << min(job.Attempt-1, 7))
				st.Deliveries[i] = job
				outcome = "retry"
				if job.Failed {
					outcome = "failed"
				}
			}
			return nil
		}
		return integration.ErrSkip
	})
	if errors.Is(err, integration.ErrSkip) {
		return
	}
	if err != nil {
		outcome = "queue_error"
	}
	_ = s.apps.Record(integration.Audit{Request: event.ID, App: a.ID, Key: a.HookKeyID, Server: event.Server, Action: "webhook." + event.Type, Code: status, Result: outcome})
}
