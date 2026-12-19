package firewall

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"realmctl/internal/model"
)

// Port is one forwarded listen port the filter guards. Addr is the canonical
// listen address, including 0.0.0.0 or :: for a family-wide wildcard, so a
// wildcard in one family never filters another service in the other family.
type Port struct {
	Proto string `json:"proto"`
	Port  int    `json:"port"`
	Addr  string `json:"addr"`
}

type Plan struct {
	Idle  bool
	V4    []string
	V6    []string
	Ports []Port
}

func Build(st model.State) Plan {
	var v4, v6 []string
	for _, item := range st.Allows {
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
	var ports []Port
	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		for _, addr := range listenScopes(rule.ListenAddr) {
			if rule.TCP {
				ports = append(ports, Port{Proto: "tcp", Port: rule.ListenPort, Addr: addr})
			}
			if rule.UDP {
				ports = append(ports, Port{Proto: "udp", Port: rule.ListenPort, Addr: addr})
			}
		}
	}
	plan := Plan{
		V4:    uniqueSorted(v4),
		V6:    uniqueSorted(v6),
		Ports: UnionPorts(ports, nil),
	}
	plan.Idle = len(plan.Ports) == 0
	return plan
}

func listenScopes(addr string) []string {
	ip := net.ParseIP(strings.Trim(addr, "[]"))
	if ip == nil {
		return []string{addr}
	}
	if v4 := ip.To4(); v4 != nil {
		return []string{v4.String()}
	}
	addr = ip.String()
	if ip.IsUnspecified() {
		// realm's IPv6 wildcard listener may accept IPv4-mapped connections on
		// Linux, so guard both address families for ::. An explicit 0.0.0.0 is
		// IPv4-only and stays scoped to IPv4.
		return []string{"0.0.0.0", addr}
	}
	return []string{addr}
}

func family(addr string) string {
	if strings.Contains(addr, ":") {
		return "6"
	}
	return "4"
}

func wildcard(addr string) bool {
	ip := net.ParseIP(addr)
	return ip != nil && ip.IsUnspecified()
}

// UnionPorts returns the sorted, de-duplicated union of a and b.
func UnionPorts(a, b []Port) []Port {
	seen := map[Port]struct{}{}
	out := []Port{}
	for _, list := range [][]Port{a, b} {
		for _, p := range list {
			if _, ok := seen[p]; ok {
				continue
			}
			seen[p] = struct{}{}
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.Proto != y.Proto {
			return x.Proto < y.Proto
		}
		if x.Addr != y.Addr {
			return x.Addr < y.Addr
		}
		return x.Port < y.Port
	})
	return out
}

func SamePorts(a, b []Port) bool {
	a, b = UnionPorts(a, nil), UnionPorts(b, nil)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type portGroup struct {
	proto string
	addr  string
	ports []int
}

// groups bundles ports by protocol and destination address, in a stable order.
func groups(ports []Port) []portGroup {
	var out []portGroup
	index := map[[2]string]int{}
	for _, p := range UnionPorts(ports, nil) {
		key := [2]string{p.Proto, p.Addr}
		i, ok := index[key]
		if !ok {
			i = len(out)
			index[key] = i
			out = append(out, portGroup{proto: p.Proto, addr: p.Addr})
		}
		out[i].ports = append(out[i].ports, p.Port)
	}
	return out
}

func (p Plan) NFTTransaction() string {
	return "add table inet realmctl\ndelete table inet realmctl\n" + p.NFT()
}

func (p Plan) NFT() string {
	if p.Idle {
		return "# 没有启用的转发，不安装 realmctl 防火墙表。\n"
	}
	var b strings.Builder
	b.WriteString("table inet realmctl {\n")
	// auto-merge: an address inside an allowed network (or two overlapping
	// networks) would otherwise make nft reject the whole ruleset.
	if len(p.V4) > 0 {
		fmt.Fprintf(&b, "  set src4 {\n    type ipv4_addr\n    flags interval\n    auto-merge\n    elements = { %s }\n  }\n", strings.Join(p.V4, ", "))
	}
	if len(p.V6) > 0 {
		fmt.Fprintf(&b, "  set src6 {\n    type ipv6_addr\n    flags interval\n    auto-merge\n    elements = { %s }\n  }\n", strings.Join(p.V6, ", "))
	}
	b.WriteString("  chain input {\n")
	b.WriteString("    type filter hook input priority filter - 10; policy accept;\n")
	b.WriteString("    iif \"lo\" accept\n")
	for _, g := range groups(p.Ports) {
		fam := family(g.addr)
		match := g.proto + " dport { " + joinPorts(g.ports) + " }"
		if wildcard(g.addr) {
			if fam == "4" {
				match = "meta nfproto ipv4 " + match
			} else {
				match = "meta nfproto ipv6 " + match
			}
		} else if fam == "4" {
			match = "ip daddr " + g.addr + " " + match
		} else {
			match = "ip6 daddr " + g.addr + " " + match
		}
		if fam == "4" && len(p.V4) > 0 {
			fmt.Fprintf(&b, "    %s ip saddr @src4 accept\n", match)
		}
		if fam == "6" && len(p.V6) > 0 {
			fmt.Fprintf(&b, "    %s ip6 saddr @src6 accept\n", match)
		}
		fmt.Fprintf(&b, "    %s drop\n", match)
	}
	b.WriteString("  }\n}\n")
	return b.String()
}

// LocalIPTablesScript mirrors the same ipset choice made by applyIPTables.
func (p Plan) LocalIPTablesScript() string {
	return p.IPTablesScript(look("ipset") != "")
}

// IPTablesScript is the shell equivalent of what applyIPTables does, for preview.
func (p Plan) IPTablesScript(useIPSet bool) string {
	var b strings.Builder
	if p.Idle {
		b.WriteString("# 撤掉 realmctl 的 iptables 规则\n")
		for _, line := range clearIPTablesLines(useIPSet) {
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	if useIPSet {
		b.WriteString(setScript("realmctl4", "inet", p.V4))
		b.WriteString(setScript("realmctl6", "inet6", p.V6))
	}
	b.WriteString(familyScript("iptables", p, useIPSet, p.V4))
	b.WriteString(familyScript("ip6tables", p, useIPSet, p.V6))
	return b.String()
}

func familyScript(bin string, p Plan, useSet bool, src []string) string {
	marker := "REALMCTL_" + strings.ToUpper(bin)
	var b strings.Builder
	fmt.Fprintf(&b, "%s -N REALMCTL 2>/dev/null || true\n", bin)
	fmt.Fprintf(&b, "%s-restore --noflush <<'%s' || exit $?\n", bin, marker)
	b.WriteString(chainRestore(bin, p, useSet, src))
	fmt.Fprintf(&b, "%s\n", marker)
	fmt.Fprintf(&b, "%s -C INPUT -j REALMCTL || %s -I INPUT 1 -j REALMCTL\n", bin, bin)
	return b.String()
}

func clearIPTablesLines(useIPSet bool) []string {
	var lines []string
	for _, bin := range []string{"iptables", "ip6tables"} {
		lines = append(lines,
			bin+" -D INPUT -j REALMCTL",
			bin+" -F REALMCTL",
			bin+" -X REALMCTL",
		)
	}
	if !useIPSet {
		return lines
	}
	lines = append(lines,
		"ipset destroy realmctl4", "ipset destroy realmctl6",
		"ipset destroy realmctl4-new", "ipset destroy realmctl6-new",
	)
	return lines
}

// ipset's hash:net does not accept a zero-length prefix. Each set holds one
// address family, so its two /1 halves cover the same sources, including any
// narrower entries. Leave the stored configuration and other backends alone.
func ipsetEntries(elems []string) []string {
	for _, elem := range elems {
		switch elem {
		case "0.0.0.0/0":
			return []string{"0.0.0.0/1", "128.0.0.0/1"}
		case "::/0":
			return []string{"::/1", "8000::/1"}
		}
	}
	return elems
}

// setScript fills a scratch set and swaps it in, so the live set is never empty.
func setScript(name, family string, elems []string) string {
	if len(elems) == 0 {
		return "# " + name + " 没有地址，换好规则后删掉：ipset destroy " + name + "\n"
	}
	tmp := name + "-new"
	var b strings.Builder
	fmt.Fprintf(&b, "ipset create %s hash:net family %s -exist\n", name, family)
	fmt.Fprintf(&b, "ipset create %s hash:net family %s -exist\n", tmp, family)
	fmt.Fprintf(&b, "ipset flush %s\n", tmp)
	for _, elem := range ipsetEntries(elems) {
		fmt.Fprintf(&b, "ipset add %s %s -exist\n", tmp, elem)
	}
	fmt.Fprintf(&b, "ipset swap %s %s\n", tmp, name)
	fmt.Fprintf(&b, "ipset destroy %s\n", tmp)
	return b.String()
}

// ruleLines renders the REALMCTL chain for one address family.
func ruleLines(plan Plan, useSet bool, src []string, setName string, v6 bool) []string {
	lines := []string{"-A REALMCTL -i lo -j ACCEPT"}
	for _, p := range UnionPorts(plan.Ports, nil) {
		fam := family(p.Addr)
		if (fam == "4" && v6) || (fam == "6" && !v6) {
			continue
		}
		dest := ""
		if !wildcard(p.Addr) {
			dest = " -d " + p.Addr
		}
		if useSet && len(src) > 0 {
			lines = append(lines, fmt.Sprintf("-A REALMCTL -p %s%s -m set --match-set %s src --dport %d -j ACCEPT", p.Proto, dest, setName, p.Port))
		} else {
			for _, addr := range src {
				lines = append(lines, fmt.Sprintf("-A REALMCTL -p %s%s -s %s --dport %d -j ACCEPT", p.Proto, dest, addr, p.Port))
			}
		}
		lines = append(lines, fmt.Sprintf("-A REALMCTL -p %s%s --dport %d -j DROP", p.Proto, dest, p.Port))
	}
	return lines
}

func addNet(v4, v6 *[]string, value string) {
	if strings.Contains(value, "/") {
		ip, netw, err := net.ParseCIDR(value)
		if err != nil {
			return
		}
		if ip.To4() != nil {
			*v4 = append(*v4, netw.String())
		} else {
			*v6 = append(*v6, netw.String())
		}
		return
	}
	ip := net.ParseIP(value)
	if ip == nil {
		return
	}
	if v4ip := ip.To4(); v4ip != nil {
		*v4 = append(*v4, v4ip.String())
		return
	}
	*v6 = append(*v6, ip.String())
}

func uniqueSorted(in []string) []string {
	seen := map[string]struct{}{}
	var out []string
	for _, item := range in {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func joinPorts(ports []int) string {
	parts := make([]string, len(ports))
	for i, port := range ports {
		parts[i] = strconv.Itoa(port)
	}
	return strings.Join(parts, ", ")
}

func SourceCount(st model.State) int {
	plan := Build(st)
	return len(plan.V4) + len(plan.V6)
}
