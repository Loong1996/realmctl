package integration

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"unicode"

	"realmctl/internal/ops"
)

// Range is inclusive. A missing end denotes one port.
type Range struct {
	Start int `json:"start"`
	End   int `json:"end,omitempty"`
	Step  int `json:"step,omitempty"`
}

func (r Range) Last() int {
	if r.End == 0 {
		return r.Start
	}
	return r.End
}
func (r Range) Contains(n int) bool {
	return n >= r.Start && n <= r.Last() && (n-r.Start)%max(1, r.Step) == 0
}
func InRanges(ranges []Range, n int) bool {
	for _, r := range ranges {
		if r.Contains(n) {
			return true
		}
	}
	return false
}
func ValidRanges(ranges []Range) bool {
	if len(ranges) > 128 || ranges != nil && len(ranges) == 0 {
		return false
	}
	for _, r := range ranges {
		if r.Start < 1 || r.Last() < r.Start || r.Last() > 65535 || r.Step < 0 || r.Step > 65535 {
			return false
		}
	}
	return true
}

const (
	Direct   = "direct"
	Request  = "request"
	ReadOnly = "read"
	Deny     = "deny"
)

var actionNames = []string{"create", "update", "delete", "toggle", "reuse"}

type Policy struct {
	Mode        string   `json:"mode"`
	Actions     []string `json:"actions,omitempty"`
	Listen      []string `json:"listen_addresses,omitempty"`
	Ports       []Range  `json:"listen_ports,omitempty"`
	Targets     []string `json:"target_addresses,omitempty"`
	Destination []Range  `json:"target_ports,omitempty"`
	Next        []string `json:"next_servers,omitempty"`
	Protocols   []string `json:"protocols,omitempty"`
}

func (g Grant) Limited() bool {
	return g.ListedOnly || g.Mode != "" || g.Group != "" || len(g.Policies) > 0 || g.OwnOnly || len(g.Paths) > 0 || g.MaxRules > 0 || g.MaxPaths > 0
}
func (g Grant) CanChange() bool {
	for _, s := range []string{"rules:write", "rules:toggle", "rules:create", "rules:update", "rules:delete", "rules:manage_own", "paths:write", "proposals:submit", "health:check"} {
		if g.Has(s) {
			return true
		}
	}
	return false
}

// MaySeeUnlistedOwn keeps the historical explicit create/manage-own
// exception for grants that did not opt into a fixed rule selection.
func (g Grant) MaySeeUnlistedOwn() bool {
	return !g.ListedOnly && (g.Has("rules:create") || g.Has("rules:manage_own"))
}

func (g Grant) CanAct(action string, own bool) bool {
	switch action {
	case "reuse":
		return g.Has("rules:read") && g.Has("paths:write")
	case "create":
		// Legacy grants pinned to existing IDs cannot acquire creation
		// rights on upgrade. A new, explicit create grant can coexist.
		return !g.ListedOnly && (g.Has("rules:create") || g.Allows("", "rules:write"))
	case "enable", "disable", "toggle":
		return g.Has("rules:toggle") || own && g.Has("rules:manage_own")
	case "delete", "update":
		return g.Has("rules:"+action) || g.Has("rules:write") || own && g.Has("rules:manage_own")
	}
	return false
}
func (g Grant) Editable(id string) bool {
	return (g.Has("rules:write") || g.Has("rules:update")) && (len(g.Write) == 0 || slices.Contains(g.Write, id))
}
func ValidProtocols(values []string) bool {
	return validList(values, 2, func(s string) bool { return s == "tcp" || s == "udp" })
}
func validList(list []string, limit int, ok func(string) bool) bool {
	if list != nil && len(list) == 0 || len(list) > limit {
		return false
	}
	for i, v := range list {
		if !ok(v) || slices.Contains(list[:i], v) {
			return false
		}
	}
	return true
}
func (g Grant) validatePolicy() error {
	bad := errors.New("应用策略的模式、操作、地址、端口、协议或资源范围无效")
	if g.Mode != "" && g.Mode != Direct && g.Mode != ReadOnly && g.Mode != Request || g.Mode == ReadOnly && g.CanChange() || g.Mode == Request && !g.Has("proposals:submit") {
		return bad
	}
	if len([]rune(g.Group)) > 64 || strings.TrimSpace(g.Group) != g.Group || strings.IndexFunc(g.Group, unicode.IsControl) >= 0 ||
		!validList(g.Paths, 256, ObjectID.MatchString) || len(g.Paths) > 0 && !g.Has("paths:read") ||
		g.MaxRules < 0 || g.MaxRules > 65535 || g.MaxPaths < 0 || g.MaxPaths > 10000 || g.Policies != nil && len(g.Policies) == 0 || len(g.Policies) > 32 {
		return bad
	}
	for _, p := range g.Policies {
		if p.Mode != Direct && p.Mode != Request && p.Mode != Deny && p.Mode != ReadOnly || p.Mode == Request && !g.Has("proposals:submit") {
			return bad
		}
		if !validList(p.Actions, 5, func(s string) bool { return slices.Contains(actionNames, s) }) ||
			!ValidProtocols(p.Protocols) || !ValidRanges(p.Ports) || !ValidRanges(p.Destination) ||
			!validList(p.Next, 128, ServerID.MatchString) ||
			!validList(p.Listen, 64, func(s string) bool { return network(s, false) }) ||
			!validList(p.Targets, 64, func(s string) bool { return network(s, true) }) {
			return bad
		}
	}
	return nil
}
func network(value string, dns bool) bool {
	if p, e := netip.ParsePrefix(value); e == nil {
		return p.Addr().Zone() == "" && !p.Addr().Is4In6() && p.Masked().String() == value
	}
	if ip, e := netip.ParseAddr(value); e == nil {
		return ip.Zone() == "" && !ip.Is4In6() && ip.String() == value
	}
	v, e := ops.BusinessHost(value)
	return dns && e == nil && v == value
}
func AddressMatch(list []string, value string) bool {
	if len(list) == 0 {
		return true
	}
	ip, _ := netip.ParseAddr(value)
	for _, v := range list {
		if v == value {
			return true
		}
		if p, e := netip.ParsePrefix(v); e == nil && p.Contains(ip) {
			return true
		}
	}
	return false
}
