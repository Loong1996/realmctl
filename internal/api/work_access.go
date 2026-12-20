package api

import (
	"context"
	"net/http"
	"slices"
	"sort"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/workflow"
)

func canReview(who account, row workflow.Summary) bool {
	if !who.admin() && !(who.Role == "manage" && who.Approve) {
		return false
	}
	for _, id := range row.Servers {
		if !who.sees(id) {
			return false
		}
	}
	return true
}

func (s *Server) panelPrincipal(actor model.Operator) integration.Principal {
	a := integration.Entry{}
	a.ID = "local-management"
	a.Name = "独立管理面板"
	a.Subject = actor.ID
	a.Kind = "panel"
	a.Tenant = "local"
	a.Generation = subjectVersion(s.Engine.Store.Snapshot(), actor.ID)
	var ids []string
	for id := range s.serverNames() {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		a.Grants = append(a.Grants, integration.Grant{Server: id, Internal: true, Scopes: integration.AllScopes})
	}
	return integration.Principal{Entry: a, Scopes: integration.AllScopes, Source: "panel"}
}
func (s *Server) managedSubmit(w http.ResponseWriter, r *http.Request) {
	who := operator(r)
	if !who.admin() {
		writeErr(w, 403, "仅管理员可直接编排线路")
		return
	}
	p := s.panelPrincipal(who.Operator)
	v := externalRequest{server: s, app: p, r: r, w: w, audit: integration.Audit{Request: integration.Random(12), App: p.ID, Subject: p.Subject}, valid: func() bool {
		return p.Generation != "" && subjectVersion(s.Engine.Store.Snapshot(), p.Subject) == p.Generation
	}}
	w.Header().Set("X-Request-ID", v.audit.Request)
	v.submit("paths", r.URL.Path == "/api/work/preview", "")
	_ = s.apps.Record(v.audit)
}

// Approval reconstitutes the exact submitted identity from the live grant,
// never from a server token or a cached, elevated set of scopes.
func (s *Server) principal(j workflow.Job) (integration.Principal, bool) {
	id := j.Identity
	state := s.Engine.Store.Snapshot()
	now := time.Now()
	if id.Source == "panel" {
		actor, ok := integration.Subject(state, id.Subject)
		if !ok || actor.Role != "admin" || subjectVersion(state, id.Subject) != id.Generation {
			return integration.Principal{}, false
		}
		return s.panelPrincipal(actor), true
	}
	st := s.apps.Read()
	a, ok := st.Apps[id.App]
	if !ok || a.Paused || !a.Expires.After(now) || a.Generation != id.Generation || a.Tenant != id.Tenant || a.Subject != id.Subject || a.Kind != id.Source || !a.SubjectValid(state) {
		return integration.Principal{}, false
	}
	p := integration.Principal{Entry: a, Source: id.Source, Scopes: id.Scopes, Family: id.Family, UserVersion: id.UserVersion}
	if id.Source == "oauth" {
		if id.Family == "" || subjectVersion(state, id.Subject) != id.UserVersion {
			return integration.Principal{}, false
		}
		allowed := false
		for _, t := range st.Tokens {
			if t.Family != id.Family || t.AppID != id.App || t.Subject != id.Subject || t.UserVersion != id.UserVersion || t.Audience != s.apiAudience() || !t.RefreshExpires.After(now) || t.KeyID != a.KeyID {
				continue
			}
			allowed = true
			for _, scope := range id.Scopes {
				if !slices.Contains(t.Scopes, scope) {
					allowed = false
				}
			}
			if allowed {
				break
			}
		}
		if !allowed {
			return integration.Principal{}, false
		}
	}
	for _, server := range j.Servers {
		g, ok := p.Grant(server)
		if !ok || !s.flows.Read().Enabled(g) || j.Approval && !g.Has("proposals:submit") {
			return integration.Principal{}, false
		}
	}
	return p, true
}
func (s *Server) approvalLive(j workflow.Job) bool {
	if !j.Approval {
		return true
	}
	st := s.Engine.Store.Snapshot()
	u, ok := integration.Subject(st, j.Actor)
	return ok && !(j.Source == "oauth" && j.Subject == u.ID) && j.ReviewerVersion != "" && j.ReviewerVersion == subjectVersion(st, u.ID) && canReview(account{u}, j.Summary)
}
func (s *Server) revalidate(ctx context.Context, j workflow.Job) (integration.Principal, *planFault) {
	p, ok := s.principal(j)
	if !ok {
		return p, fault(403, "authorization_changed")
	}
	if !time.Now().Before(j.Expires) {
		return p, fault(409, "proposal_expired")
	}
	current, bad := s.compile(ctx, p, j.Intent, j.ID)
	if bad != nil {
		return p, bad
	}
	if current.Baseline != j.Baseline || current.IntentHash != j.IntentHash || current.Approval && !j.Approval {
		return p, fault(412, "stale_preview")
	}
	return p, nil
}

func (s *Server) wakeJobs() {
	select {
	case s.workSignal <- struct{}{}:
	default:
	}
}
func (s *Server) jobEvent(j workflow.Job) {
	s.jobNotifications(j)
	_ = s.apps.Record(integration.Audit{App: j.App, Subject: j.Actor, Action: "plan." + j.Status, Operation: j.ID, Code: 200, Result: j.Reason})
}
