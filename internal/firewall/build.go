package firewall

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	"realmctl/internal/model"
)

type Plan struct {
	Idle     bool
	V4       []string
	V6       []string
	TCPPorts []int
	UDPPorts []int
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
	tcpSet := map[int]struct{}{}
	udpSet := map[int]struct{}{}
	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		if rule.TCP {
			tcpSet[rule.ListenPort] = struct{}{}
		}
		if rule.UDP {
			udpSet[rule.ListenPort] = struct{}{}
		}
	}
	plan := Plan{
		V4:       uniqueSorted(v4),
		V6:       uniqueSorted(v6),
		TCPPorts: keys(tcpSet),
		UDPPorts: keys(udpSet),
	}
	plan.Idle = len(plan.TCPPorts) == 0 && len(plan.UDPPorts) == 0
	return plan
}

func (p Plan) NFT() string {
	if p.Idle {
		return "# 没有启用的转发，不安装 realmctl 防火墙表。\n"
	}
	var b strings.Builder
	b.WriteString("table inet realmctl {\n")
	if len(p.V4) > 0 {
		fmt.Fprintf(&b, "  set src4 {\n    type ipv4_addr\n    flags interval\n    elements = { %s }\n  }\n", strings.Join(p.V4, ", "))
	}
	if len(p.V6) > 0 {
		fmt.Fprintf(&b, "  set src6 {\n    type ipv6_addr\n    flags interval\n    elements = { %s }\n  }\n", strings.Join(p.V6, ", "))
	}
	b.WriteString("  chain input {\n")
	b.WriteString("    type filter hook input priority filter - 10; policy accept;\n")
	write := func(proto string, ports []int) {
		if len(ports) == 0 {
			return
		}
		list := joinPorts(ports)
		if len(p.V4) > 0 {
			fmt.Fprintf(&b, "    %s dport { %s } ip saddr @src4 accept\n", proto, list)
		}
		if len(p.V6) > 0 {
			fmt.Fprintf(&b, "    %s dport { %s } ip6 saddr @src6 accept\n", proto, list)
		}
		fmt.Fprintf(&b, "    %s dport { %s } drop\n", proto, list)
	}
	write("tcp", p.TCPPorts)
	write("udp", p.UDPPorts)
	b.WriteString("  }\n}\n")
	return b.String()
}

func (p Plan) IPTablesScript(useIPSet bool) string {
	var b strings.Builder
	if p.Idle {
		b.WriteString("# 撤掉 realmctl 的 iptables 规则\n")
		for _, line := range clearIPTablesLines() {
			b.WriteString(line + "\n")
		}
		return b.String()
	}
	if useIPSet {
		b.WriteString(setScript("realmctl4", "inet", p.V4))
		b.WriteString(setScript("realmctl6", "inet6", p.V6))
	}
	b.WriteString(strings.Join(familyLines("iptables", p, useIPSet, p.V4), "\n"))
	b.WriteString("\n")
	b.WriteString(strings.Join(familyLines("ip6tables", p, useIPSet, p.V6), "\n"))
	b.WriteString("\n")
	return b.String()
}

func familyLines(bin string, p Plan, useIPSet bool, src []string) []string {
	setName := "realmctl4"
	if bin == "ip6tables" {
		setName = "realmctl6"
	}
	lines := []string{
		bin + " -D INPUT -j REALMCTL",
		bin + " -F REALMCTL",
		bin + " -X REALMCTL",
		bin + " -N REALMCTL",
		bin + " -I INPUT 1 -j REALMCTL",
	}
	addAccept := func(proto string, port int) {
		if useIPSet && len(src) > 0 {
			lines = append(lines, fmt.Sprintf("%s -A REALMCTL -p %s -m set --match-set %s src --dport %d -j ACCEPT", bin, proto, setName, port))
			return
		}
		for _, addr := range src {
			lines = append(lines, fmt.Sprintf("%s -A REALMCTL -p %s -s %s --dport %d -j ACCEPT", bin, proto, addr, port))
		}
	}
	for _, port := range p.TCPPorts {
		addAccept("tcp", port)
		lines = append(lines, fmt.Sprintf("%s -A REALMCTL -p tcp --dport %d -j DROP", bin, port))
	}
	for _, port := range p.UDPPorts {
		addAccept("udp", port)
		lines = append(lines, fmt.Sprintf("%s -A REALMCTL -p udp --dport %d -j DROP", bin, port))
	}
	return lines
}

func clearIPTablesLines() []string {
	var lines []string
	for _, bin := range []string{"iptables", "ip6tables"} {
		lines = append(lines,
			bin+" -D INPUT -j REALMCTL",
			bin+" -F REALMCTL",
			bin+" -X REALMCTL",
		)
	}
	lines = append(lines, "ipset destroy realmctl4", "ipset destroy realmctl6")
	return lines
}

func setScript(name, family string, elems []string) string {
	if len(elems) == 0 {
		return "ipset destroy " + name + "\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "ipset create %s hash:net family %s -exist\n", name, family)
	fmt.Fprintf(&b, "ipset flush %s\n", name)
	for _, elem := range elems {
		fmt.Fprintf(&b, "ipset add %s %s\n", name, elem)
	}
	return b.String()
}

func addNet(v4, v6 *[]string, value string) {
	if strings.Contains(value, "/") {
		ip, _, err := net.ParseCIDR(value)
		if err != nil {
			return
		}
		if ip.To4() != nil {
			*v4 = append(*v4, value)
		} else {
			*v6 = append(*v6, value)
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

func keys(set map[int]struct{}) []int {
	out := make([]int, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	sort.Ints(out)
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
