package workflow

import (
	"net/netip"
	"realmctl/internal/integration"
	"realmctl/internal/model"
	"slices"
)

type Decision struct {
	Mode   string `json:"mode"`
	Reason string `json:"denied_reason,omitempty"`
}

func Refuse(reason string) Decision { return Decision{Mode: integration.Deny, Reason: reason} }
func (d Decision) Allowed() bool {
	return d.Mode == integration.Direct || d.Mode == integration.Request
}
func (d Decision) Combine(next Decision) Decision {
	if d.Mode == integration.Deny {
		return d
	}
	if next.Mode == integration.Deny || d.Mode == "" || next.Mode == integration.Request {
		return next
	}
	return d
}

func (c Catalog) Enabled(g integration.Grant) bool {
	p, registered := c.Profiles[g.Server]
	if registered && !p.AllowApps && !g.Internal {
		return false
	}
	return g.Group == "" || registered && p.Group == g.Group
}
func (c Catalog) Own(a integration.Application, server string, r model.Rule) bool {
	owner, ok := c.OwnerOf(server, r)
	return ok && owner.App == a.ID && owner.Tenant == a.Tenant
}
func (c Catalog) addressOf(id, host string) bool {
	for _, a := range c.Profiles[id].Addresses {
		if a.Kind != "client" && a.Host == host {
			return true
		}
	}
	return false
}
func (c Catalog) Next(g integration.Grant, r model.Rule) string {
	found := ""
	for _, id := range c.Profiles[g.Server].Next {
		if c.addressOf(id, r.RemoteHost) {
			if found != "" {
				return ""
			}
			found = id
		}
	}
	return found
}

// A policy row matches as a whole. Hosts and ports from different rows
// can never be combined to authorize a new endpoint.
func matchRule(p integration.Policy, r model.Rule, next string) bool {
	return matchDimensions(p, r, next) && integration.AddressMatch(p.Listen, r.ListenAddr) && Supports(p.Protocols, r.TCP, r.UDP)
}

func matchDimensions(p integration.Policy, r model.Rule, next string) bool {
	return (len(p.Ports) == 0 || integration.InRanges(p.Ports, r.ListenPort)) &&
		integration.AddressMatch(p.Targets, r.RemoteHost) && (len(p.Destination) == 0 || integration.InRanges(p.Destination, r.RemotePort)) &&
		(len(p.Next) == 0 || slices.Contains(p.Next, next))
}

// Narrow restrictions still apply to a request covering a superset. A
// wildcard bind covers the specific local IP and a dual protocol listener
// includes a UDP-only prohibition. A positive grant must cover the whole row.
func overlapsPolicy(p integration.Policy, r model.Rule, next string) bool {
	if !matchDimensions(p, r, next) {
		return false
	}
	if len(p.Protocols) > 0 && !(r.TCP && slices.Contains(p.Protocols, "tcp") || r.UDP && slices.Contains(p.Protocols, "udp")) {
		return false
	}
	if integration.AddressMatch(p.Listen, r.ListenAddr) {
		return true
	}
	ip, err := netip.ParseAddr(r.ListenAddr)
	if err != nil || !ip.IsUnspecified() {
		return false
	}
	if ip.Is6() {
		return true
	}
	for _, addr := range p.Listen {
		if v, e := netip.ParseAddr(addr); e == nil && v.Is4() {
			return true
		}
		if v, e := netip.ParsePrefix(addr); e == nil && v.Addr().Is4() {
			return true
		}
	}
	return false
}

func (c Catalog) Visible(a integration.Application, g integration.Grant, r model.Rule) bool {
	if !g.Has("rules:read") || !c.Enabled(g) {
		return false
	}
	if len(g.Paths) > 0 {
		matched := false
		for _, id := range g.Paths {
			p, ok := c.Paths[id]
			if !ok || p.Tenant != a.Tenant {
				continue
			}
			for _, h := range p.Hops {
				if h.Server == g.Server && h.Rule == r.ID && h.Fingerprint == Fingerprint(r) {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			return false
		}
	}
	own := c.Own(a, g.Server, r)
	if len(g.Rules) > 0 && !slices.Contains(g.Rules, r.ID) && !(own && g.MaySeeUnlistedOwn()) {
		return false
	}
	if g.OwnOnly && !own && !slices.Contains(g.Rules, r.ID) {
		return false
	}
	if o, ok := c.Owners[Key(g.Server, r.ID)]; ok && o.Tenant != a.Tenant {
		return false
	}
	return VisibleEndpoint(g, r, c.Next(g, r))
}

// A logical binding carries an immutable copy of the original endpoints.
// Re-evaluate those even on cached reads after a grant narrows.
func VisibleEndpoint(g integration.Grant, r model.Rule, next string) bool {
	if len(g.Policies) == 0 {
		return true
	}
	any := false
	for _, p := range g.Policies {
		if p.Mode == integration.Deny && len(p.Actions) == 0 && overlapsPolicy(p, r, next) {
			return false
		}
		if matchRule(p, r, next) {
			if p.Mode != integration.Deny {
				any = true
			}
		}
	}
	return any
}

// The old rules:write grant was explicitly unrestricted. An existing
// toggle-only grant also remains usable without a business profile.
func LegacyEndpoints(g integration.Grant) bool {
	return !g.Limited() && (g.Has("rules:write") || !g.Has("rules:create") && !g.Has("rules:update") && !g.Has("rules:manage_own"))
}

func (c Catalog) CheckEndpoint(g integration.Grant, r model.Rule, next string) string {
	p, ok := c.Profiles[g.Server]
	if !c.Enabled(g) {
		return "server_denied"
	}
	if !ok {
		if LegacyEndpoints(g) {
			return ""
		}
		if len(g.Policies) == 0 || next != "" {
			return "profile_required"
		}
		return ""
	}
	if why := p.PortReason(r.ListenPort); why != "" {
		return why
	}
	if len(p.Listen) > 0 && !slices.Contains(p.Listen, r.ListenAddr) {
		return "bind_denied"
	}
	if !Supports(p.Protocols, r.TCP, r.UDP) {
		return "protocol_denied"
	}
	if next != "" {
		q, registered := c.Profiles[next]
		if !registered || !q.AllowApps && !g.Internal || !slices.Contains(p.Next, next) || !c.addressOf(next, r.RemoteHost) {
			return "next_server_denied"
		}
		return ""
	}
	if !p.Destination(r) {
		return "target_denied"
	}
	return ""
}

func (c Catalog) Decide(a integration.Application, g integration.Grant, action string, r model.Rule, next string) Decision {
	if !c.Enabled(g) || g.Mode == integration.ReadOnly || !g.Has("rules:read") {
		return Refuse("scope_denied")
	}
	create := action == "create"
	own := !create && c.Own(a, g.Server, r)
	if action == "enable" || action == "disable" {
		action = "toggle"
	}
	if !g.CanAct(action, own) {
		return Refuse("scope_denied")
	}
	if !create {
		if !c.Visible(a, g, r) {
			return Refuse("resource_denied")
		}
		if g.ListedOnly && len(g.Write) > 0 && !slices.Contains(g.Write, r.ID) {
			return Refuse("resource_denied")
		}
		if action != "reuse" {
			if o, ok := c.Owners[Key(g.Server, r.ID)]; ok && !own && o.App != "" {
				return Refuse("ownership_required")
			}
			outside := len(g.Rules) > 0 && !slices.Contains(g.Rules, r.ID) || len(g.Write) > 0 && !slices.Contains(g.Write, r.ID)
			if g.OwnOnly && !own || outside && !(own && !g.ListedOnly && g.Has("rules:manage_own")) {
				return Refuse("ownership_required")
			}
		}
	}
	return c.Endpoint(g, action, r, next)
}

func (c Catalog) Endpoint(g integration.Grant, action string, r model.Rule, next string) Decision {
	if action == "enable" || action == "disable" {
		action = "toggle"
	}
	if why := c.CheckEndpoint(g, r, next); why != "" {
		return Refuse(why)
	}
	d := Decision{Mode: integration.Direct}
	if g.Mode == integration.Request {
		d.Mode = g.Mode
	}
	if len(g.Policies) > 0 {
		matched := false
		for _, p := range g.Policies {
			if len(p.Actions) > 0 && !slices.Contains(p.Actions, action) {
				continue
			}
			if p.Mode != integration.Direct && overlapsPolicy(p, r, next) {
				if p.Mode == integration.Request {
					d.Mode = integration.Request
				} else {
					return Refuse("policy_denied")
				}
			}
			if !matchRule(p, r, next) {
				continue
			}
			if _, ok := c.Profiles[g.Server]; !ok && len(p.Targets) == 0 && len(p.Next) == 0 {
				return Refuse("target_denied")
			}
			matched = true
			if p.Mode == integration.Request {
				d.Mode = p.Mode
			}
		}
		if !matched {
			return Refuse("policy_denied")
		}
	}
	if d.Mode == integration.Request && !g.Has("proposals:submit") {
		return Refuse("scope_denied")
	}
	return d
}

// Update checks both images for every operation represented by a full
// replacement. Editing a target must not smuggle in a forbidden toggle.
func (c Catalog) Replace(a integration.Application, g integration.Grant, before, after model.Rule, next string) Decision {
	previous := c.Next(g, before)
	d := c.Decide(a, g, "update", before, previous).Combine(c.Endpoint(g, "update", after, next))
	if before.Enabled != after.Enabled {
		d = d.Combine(c.Decide(a, g, "toggle", before, previous)).Combine(c.Endpoint(g, "toggle", after, next))
	}
	return d
}

// Port inventory does not receive a destination from callers. Apply the
// listener part of the grant, including explicit denies, before exposing
// occupancy. Endpoint-specific rights are subsequently checked in a plan.
func PortVisible(g integration.Grant, want model.Rule) bool {
	if len(g.Policies) == 0 {
		return true
	}
	visible := false
	for _, row := range g.Policies {
		if len(row.Ports) > 0 && !integration.InRanges(row.Ports, want.ListenPort) {
			continue
		}
		if row.Mode == integration.Deny {
			if len(row.Targets)+len(row.Destination)+len(row.Next) == 0 && len(row.Actions) == 0 && overlapsPolicy(row, want, "") {
				return false
			}
			continue
		}
		if integration.AddressMatch(row.Listen, want.ListenAddr) && Supports(row.Protocols, want.TCP, want.UDP) {
			visible = true
		}
	}
	return visible
}
