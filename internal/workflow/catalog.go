// Package workflow holds the manager's business inventory, bindings and
// bounded intent journals. It does not hold application or SSH credentials.
package workflow

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
)

const (
	MaxProfiles = 512
	MaxBindings = 32768
	MaxPaths    = 10000
	MaxHops     = 8
	MaxCatalog  = 24 << 20
)

type Mapping struct {
	Listen int `json:"listen_port"`
	Port   int `json:"client_port"`
}
type Address struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Host    string    `json:"host"`
	Mapping []Mapping `json:"mappings,omitempty"`
}

func (a Address) Port(n int) int {
	for _, m := range a.Mapping {
		if m.Listen == n {
			return m.Port
		}
	}
	return n
}

type Target struct {
	Host      string              `json:"host"`
	Ports     []integration.Range `json:"ports"`
	Protocols []string            `json:"protocols,omitempty"`
}
type Profile struct {
	ProbeEntry   bool                `json:"probe_entry,omitempty"`
	ProbeTargets bool                `json:"probe_targets,omitempty"`
	AllowApps    bool                `json:"allow_apps"`
	Roles        []string            `json:"roles,omitempty"`
	Tags         []string            `json:"tags,omitempty"`
	Region       string              `json:"region,omitempty"`
	Country      string              `json:"country,omitempty"`
	City         string              `json:"city,omitempty"`
	ISP          string              `json:"isp,omitempty"`
	Facility     string              `json:"facility,omitempty"`
	Group        string              `json:"group,omitempty"`
	Network      string              `json:"network,omitempty"`
	Addresses    []Address           `json:"addresses,omitempty"`
	Listen       []string            `json:"listen_addresses,omitempty"`
	Protocols    []string            `json:"protocols,omitempty"`
	Ports        []integration.Range `json:"ports,omitempty"`
	Reserved     []integration.Range `json:"reserved,omitempty"`
	Excluded     []integration.Range `json:"excluded,omitempty"`
	Next         []string            `json:"next_servers,omitempty"`
	Targets      []Target            `json:"targets,omitempty"`
}

func ValidText(v string, n int) bool {
	return strings.TrimSpace(v) == v && len([]rune(v)) <= n && strings.IndexFunc(v, unicode.IsControl) < 0
}
func (p *Profile) Validate(id string, known map[string]bool) error {
	bad := errors.New("业务资料无效，请检查地址、端口范围、协议和下一跳")
	if !known[id] || len(p.Roles) > 16 || len(p.Tags) > 32 || len(p.Next) > 128 || len(p.Addresses) > 32 || len(p.Targets) > 128 || len(p.Listen) > 32 || !integration.ValidProtocols(p.Protocols) {
		return bad
	}
	for _, v := range []string{p.Region, p.Country, p.City, p.ISP, p.Facility, p.Group, p.Network} {
		if !ValidText(v, 64) {
			return bad
		}
	}
	for _, list := range [][]string{p.Roles, p.Tags, p.Next, p.Listen} {
		for i, v := range list {
			if v == "" || !ValidText(v, 64) || slices.Contains(list[:i], v) {
				return bad
			}
		}
	}
	for _, v := range p.Next {
		if !known[v] || v == id {
			return bad
		}
	}
	for _, a := range p.Listen {
		ip, e := netip.ParseAddr(a)
		if e != nil || ip.Zone() != "" || ip.Is4In6() || ip.String() != a || ip.IsMulticast() {
			return bad
		}
	}
	for _, r := range [][]integration.Range{p.Ports, p.Reserved, p.Excluded} {
		if !integration.ValidRanges(r) {
			return bad
		}
	}
	ids := map[string]bool{}
	for i, a := range p.Addresses {
		if !integration.RuleID.MatchString(a.ID) || ids[a.ID] || !slices.Contains([]string{"public", "private", "client"}, a.Kind) || len(a.Mapping) > 256 {
			return bad
		}
		ids[a.ID] = true
		host, err := ops.BusinessHost(a.Host)
		if err != nil {
			return bad
		}
		p.Addresses[i].Host = host
		used, external := map[int]bool{}, map[int]bool{}
		for _, m := range a.Mapping {
			if m.Listen < 1 || m.Listen > 65535 || m.Port < 1 || m.Port > 65535 || used[m.Listen] || external[m.Port] {
				return bad
			}
			used[m.Listen], external[m.Port] = true, true
		}
	}
	for i, v := range p.Targets {
		host, err := ops.BusinessHost(v.Host)
		if err != nil || len(v.Ports) == 0 || !integration.ValidRanges(v.Ports) || !integration.ValidProtocols(v.Protocols) {
			return bad
		}
		p.Targets[i].Host = host
	}
	return nil
}
func (p Profile) Address(id string, client bool) (Address, bool) {
	for _, a := range p.Addresses {
		if (id == "" || a.ID == id) && (client && a.Kind != "private" || !client && a.Kind != "client") {
			return a, true
		}
	}
	return Address{}, false
}
func Supports(protocols []string, tcp, udp bool) bool {
	return len(protocols) == 0 || (!tcp || slices.Contains(protocols, "tcp")) && (!udp || slices.Contains(protocols, "udp"))
}
func (p Profile) PortReason(n int) string {
	switch {
	case n < 1 || n > 65535 || len(p.Ports) > 0 && !integration.InRanges(p.Ports, n):
		return "port_out_of_range"
	case integration.InRanges(p.Reserved, n):
		return "reserved_port"
	case integration.InRanges(p.Excluded, n):
		return "excluded_port"
	}
	return ""
}
func (p Profile) Destination(r model.Rule) bool {
	for _, v := range p.Targets {
		if v.Host == r.RemoteHost && integration.InRanges(v.Ports, r.RemotePort) && Supports(v.Protocols, r.TCP, r.UDP) {
			return true
		}
	}
	return false
}

type Owner struct {
	App         string `json:"app_id"`
	Tenant      string `json:"tenant"`
	Created     string `json:"created"`
	Fingerprint string `json:"fingerprint"`
	PathManaged bool   `json:"path_managed,omitempty"`
}
type Hop struct {
	Server      string `json:"server_id"`
	Rule        string `json:"rule_id"`
	Listen      string `json:"listen_addr"`
	Port        int    `json:"listen_port"`
	Host        string `json:"remote_host"`
	Remote      int    `json:"remote_port"`
	Address     string `json:"address_id,omitempty"`
	Fingerprint string `json:"fingerprint"`
}
type Path struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Group         string    `json:"group,omitempty"`
	Priority      int       `json:"priority"`
	External      string    `json:"external_id,omitempty"`
	App           string    `json:"app_id"`
	Tenant        string    `json:"tenant"`
	ClientHost    string    `json:"client_host"`
	ClientPort    int       `json:"client_port"`
	ClientAddress string    `json:"client_address_id"`
	TCP           bool      `json:"tcp"`
	UDP           bool      `json:"udp"`
	Enabled       bool      `json:"enabled"`
	Hops          []Hop     `json:"hops"`
	Revision      string    `json:"revision"`
	Created       time.Time `json:"created_at"`
	Updated       time.Time `json:"updated_at"`
}
type Point struct {
	Probe     bool   `json:"probe,omitempty"`
	ID        string `json:"id"`
	Path      string `json:"path_id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	ISP       string `json:"isp,omitempty"`
	Region    string `json:"region,omitempty"`
	AllowApps bool   `json:"allow_apps"`
	Public    bool   `json:"public"`
	MaxBytes  int    `json:"max_bytes"`
}
type Catalog struct {
	Integrity string              `json:"integrity,omitempty"`
	refs      map[string][]string // immutable, rebuilt at publication and on open

	Version  int                `json:"version"`
	Profiles map[string]Profile `json:"profiles"`
	Owners   map[string]Owner   `json:"owners"`
	Paths    map[string]Path    `json:"paths"`
	Points   map[string]Point   `json:"points"`
	Epoch    uint64             `json:"epoch"`
	// Owner opt-in for checks on machines without a business profile.
	// Creating a profile just to toggle probes would change application access.
	PanelChecks map[string]bool `json:"panel_checks,omitempty"`
	// Marker closes the crash window between catalog publish and journal completion.
	Applied map[string]bool `json:"applied"`
}

func NewCatalog() Catalog {
	return Catalog{Version: 1, Profiles: map[string]Profile{}, Owners: map[string]Owner{}, Paths: map[string]Path{}, Points: map[string]Point{}, Applied: map[string]bool{}}
}
func Hash(v any) string              { b, _ := json.Marshal(v); return integration.Digest(string(b)) }
func Key(server, rule string) string { return server + "/" + rule }

// Display names and remarks are not part of forwarding identity.
func Fingerprint(r model.Rule) string {
	r.Name, r.Remark = "", ""
	return ops.RuleRevision(r)
}
func (c Catalog) OwnerOf(server string, r model.Rule) (Owner, bool) {
	o, ok := c.Owners[Key(server, r.ID)]
	return o, ok && r.Created != "" && o.Created == r.Created && o.Fingerprint == Fingerprint(r)
}
func (c *Catalog) indexReferences() {
	c.refs = make(map[string][]string)
	for id, p := range c.Paths {
		for _, h := range p.Hops {
			k := Key(h.Server, h.Rule)
			c.refs[k] = append(c.refs[k], id)
		}
	}
	for _, ids := range c.refs {
		slices.Sort(ids)
	}
}

// References is a read-only sorted view. During a catalog mutation the
// private copy has no index, so use the bindings as they currently stand.
func (c Catalog) References(server, rule string) []string {
	if c.refs != nil {
		return c.refs[Key(server, rule)]
	}
	var ids []string
	for id, p := range c.Paths {
		for _, h := range p.Hops {
			if h.Server == server && h.Rule == rule {
				ids = append(ids, id)
				break
			}
		}
	}
	slices.Sort(ids)
	return ids
}
func Overlap(a, b model.Rule) bool {
	if a.ListenPort != b.ListenPort || !(a.TCP && b.TCP || a.UDP && b.UDP) {
		return false
	}
	x, e1 := netip.ParseAddr(a.ListenAddr)
	y, e2 := netip.ParseAddr(b.ListenAddr)
	if e1 != nil || e2 != nil {
		return true
	}
	x, y = x.Unmap(), y.Unmap()
	if x == y || x == netip.IPv6Unspecified() || y == netip.IPv6Unspecified() {
		return true
	}
	return x.Is4() == y.Is4() && (x.IsUnspecified() || y.IsUnspecified())
}
