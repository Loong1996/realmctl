package firewall

import (
	"fmt"
	"realmctl/internal/model"
	"strings"
)

type Sources struct{ V4, V6 []string }

func resolveSources(entries []model.Allow) Sources {
	var v4, v6 []string
	for _, item := range entries {
		if !item.Enabled {
			continue
		}
		switch item.Kind {
		case "ip", "cidr":
			addNet(&v4, &v6, item.Value)
		case "domain":
			for _, ip := range item.Resolved {
				addNet(&v4, &v6, ip)
			}
		}
	}
	return Sources{uniqueSorted(v4), uniqueSorted(v6)}
}
func (p Plan) SourcesFor(port int) Sources {
	if custom, ok := p.Scoped[port]; ok {
		return custom
	}
	return Sources{p.V4, p.V6}
}
func (p Plan) blocked(port Port) bool {
	src := p.SourcesFor(port.Port)
	if family(port.Addr) == "4" {
		return len(src.V4) == 0
	}
	return len(src.V6) == 0
}
func (p Plan) BlockedPorts() int {
	usable := map[int]bool{}
	for _, port := range p.Ports {
		usable[port.Port] = usable[port.Port] || !p.blocked(port)
	}
	n := 0
	for _, open := range usable {
		if !open {
			n++
		}
	}
	return n
}

// When a listener disappears keep its old filter in place until realm has
// finished reconciling. Never substitute an unrelated server-wide allowlist.
func Cover(previous, next Plan) Plan {
	out := next
	out.Ports = UnionPorts(previous.Ports, next.Ports)
	out.Idle = len(out.Ports) == 0
	active := map[int]bool{}
	for _, p := range next.Ports {
		active[p.Port] = true
	}
	out.Scoped = make(map[int]Sources)
	for port, g := range next.Scoped {
		out.Scoped[port] = g
	}
	for _, p := range previous.Ports {
		if !active[p.Port] {
			out.Scoped[p.Port] = previous.SourcesFor(p.Port)
		}
	}
	return out
}

func (p Plan) nftGroups(b *strings.Builder) []portGroup {
	var global []Port
	var custom []portGroup
	added := map[int]bool{}
	for _, port := range UnionPorts(p.Ports, nil) {
		src, ok := p.Scoped[port.Port]
		if !ok {
			global = append(global, port)
			continue
		}
		suffix := fmt.Sprintf("_p%d", port.Port)
		if !added[port.Port] {
			writeNFTSet(b, "4", suffix, src.V4)
			writeNFTSet(b, "6", suffix, src.V6)
			added[port.Port] = true
		}
		custom = append(custom, portGroup{proto: port.Proto, addr: port.Addr, ports: []int{port.Port}, suffix: suffix})
	}
	return append(custom, groups(global)...)
}

func writeNFTSet(b *strings.Builder, fam, suffix string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "  set src%s%s {\n    type ipv%s_addr\n    flags interval\n    auto-merge\n    elements = { %s }\n  }\n", fam, suffix, fam, strings.Join(items, ", "))
}
