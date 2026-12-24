package api

import (
	"context"
	"slices"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

func canonicalBatch(b ops.RuleEdits) (ops.RuleEdits, bool) {
	if !b.Valid() {
		return b, false
	}
	b.Changes = slices.Clone(b.Changes)
	for i, e := range b.Changes {
		if e.Rule == nil {
			continue
		}
		r, err := ops.NormalizeExternal(*e.Rule)
		if err != nil {
			return b, false
		}
		b.Changes[i].Rule = ops.External(r)
	}
	return b, true
}
func ruleMap(node NodeSummary) map[string]model.Rule {
	out := make(map[string]model.Rule, len(node.Rules))
	for _, r := range node.Rules {
		out[r.ID] = r
	}
	return out
}
func desired(before model.Rule, e ops.RuleEdit) model.Rule {
	if e.Rule != nil {
		r, _ := ops.NormalizeExternal(*e.Rule)
		r.ID, r.Created, r.Policy, r.SourceIDs, r.Remark = before.ID, before.Created, before.Policy, before.SourceIDs, before.Remark
		return r
	}
	if e.Action == "enable" || e.Action == "disable" {
		before.Enabled = e.Action == "enable"
	}
	return before
}

func grantHash(p integration.Principal, g integration.Grant) string {
	return workflow.Hash([]any{p.ID, p.Tenant, p.Subject, g})
}

// Validate an entire device batch using its pre-change identities. In
// particular, an update has to satisfy both the old and the new policy.
func batchDecision(c workflow.Catalog, p integration.Principal, g integration.Grant, n NodeSummary, b ops.RuleEdits, path bool) workflow.Decision {
	if !c.Enabled(g) || !g.Has("rules:read") {
		return workflow.Refuse("scope_denied")
	}
	if n.Role != "manage" || !n.SupportsTransactions {
		return workflow.Refuse("node_read_only")
	}
	if !path && len(g.Paths) > 0 {
		return workflow.Refuse("path_restricted")
	}
	before := ruleMap(n)
	g = scoped(c, p, g, n)
	d := workflow.Decision{Mode: integration.Direct}
	count, creates := 0, 0
	for _, own := range g.Owned {
		if own {
			count++
		}
	}
	for _, e := range b.Changes {
		r, exists := before[e.ID]
		if e.Action != "create" {
			if !exists || !g.Sees(r.ID) {
				return workflow.Refuse("resource_denied")
			}
			if !path && len(c.References(g.Server, r.ID)) > 0 {
				return workflow.Refuse("path_in_use")
			}
			if e.Action != "update" {
				d = d.Combine(c.Decide(p.Application, g, e.Action, r, c.Next(g, r)))
			}
			if e.Action == "delete" && g.Owned[r.ID] {
				count--
			}
		}
		if e.Rule != nil {
			next := desired(r, e)
			dest := c.Next(g, next)
			if !path && dest != "" && !c.Endpoint(g, e.Action, next, "").Allowed() && c.Endpoint(g, e.Action, next, dest).Allowed() {
				// A bare rule has no verified downstream listener. When the grant
				// only authorizes this destination as a managed hop, require a path.
				return workflow.Refuse("path_required")
			}
			if e.Action == "create" {
				creates++
				d = d.Combine(c.Decide(p.Application, g, e.Action, next, dest))
			} else {
				d = d.Combine(c.Replace(p.Application, g, r, next, dest))
			}
		}
		if !d.Allowed() {
			return d
		}
	}
	if g.MaxRules > 0 && creates > 0 && count+creates > g.MaxRules {
		return workflow.Refuse("rule_limit")
	}
	return d
}

func saveOrigins(c *workflow.Catalog, app integration.Application, server string, b ops.RuleEdits, ids []string, n NodeSummary, path bool) error {
	byID := ruleMap(n)
	if len(ids) != len(b.Changes) {
		return workflow.ErrConflict
	}
	for i, e := range b.Changes {
		id := ids[i]
		key := workflow.Key(server, id)
		old := c.Owners[key]
		r, ok := byID[id]
		if e.Action == "delete" {
			if ok {
				return workflow.ErrConflict
			}
			delete(c.Owners, key)
			continue
		}
		if !ok || r.Created == "" {
			return workflow.ErrConflict
		}
		if e.Action == "create" {
			old = workflow.Owner{App: app.ID, Tenant: app.Tenant, Created: r.Created, PathManaged: path}
		} else if old.App == "" {
			// A permitted edit or a bind is not a transfer of ownership.
			continue
		}
		if old.App != app.ID || old.Tenant != app.Tenant || old.Created != r.Created {
			return workflow.ErrConflict
		}
		old.Fingerprint = workflow.Fingerprint(r)
		c.Owners[key] = old
	}
	return nil
}
func (s *Server) recordDirect(ctx context.Context, p integration.Principal, server string, b ops.RuleEdits, result model.RuleReceipt, claim *workflow.CatalogReservation) error {
	relevant := false
	c := s.flows.Read()
	for _, change := range b.Changes {
		if change.Action == "create" || c.Owners[workflow.Key(server, change.ID)].App != "" {
			relevant = true
			break
		}
	}
	if !relevant {
		return nil
	}
	n, _, code := s.loadNode(ctx, server)
	if code != 200 || n.Revision != result.Revision {
		return workflow.ErrConflict
	}
	update := s.flows.Update
	if claim != nil {
		update = claim.Publish
	}
	return update(func(c *workflow.Catalog) error {
		return saveOrigins(c, p.Application, server, b, result.Rules, n, false)
	})
}
