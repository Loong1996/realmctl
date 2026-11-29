package render

import (
	"net"
	"strconv"
	"strings"

	"realmctl/internal/model"
)

func Toml(st model.State, logPath string) string {
	var b strings.Builder
	b.WriteString("# 由 realmctl 生成。手改会在下次同步时被覆盖。\n")
	b.WriteString("[log]\n")
	b.WriteString("level = " + strconv.Quote(st.Settings.LogLevel) + "\n")
	b.WriteString("output = " + strconv.Quote(logPath) + "\n\n")
	b.WriteString("[dns]\n")
	b.WriteString("mode = \"ipv4_and_ipv6\"\n")
	b.WriteString("protocol = \"udp\"\n")
	b.WriteString("nameservers = [")
	for i, ns := range normalizeNS(st.Settings.Nameservers) {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(ns))
	}
	b.WriteString("]\n")
	b.WriteString("min_ttl = 30\n")
	b.WriteString("max_ttl = 300\n")
	b.WriteString("cache_size = 256\n\n")
	anyTCP, anyUDP := false, false
	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		if rule.TCP {
			anyTCP = true
		}
		if rule.UDP {
			anyUDP = true
		}
	}
	b.WriteString("[network]\n")
	if anyTCP {
		b.WriteString("no_tcp = false\n")
	} else {
		b.WriteString("no_tcp = true\n")
	}
	if anyUDP {
		b.WriteString("use_udp = true\n")
	} else {
		b.WriteString("use_udp = false\n")
	}
	b.WriteString("tcp_timeout = " + strconv.Itoa(st.Settings.TCPTimeout) + "\n")
	b.WriteString("udp_timeout = " + strconv.Itoa(st.Settings.UDPTimeout) + "\n")

	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		b.WriteString("\n[[endpoints]]\n")
		b.WriteString("listen = " + strconv.Quote(net.JoinHostPort(rule.ListenAddr, strconv.Itoa(rule.ListenPort))) + "\n")
		b.WriteString("remote = " + strconv.Quote(net.JoinHostPort(rule.RemoteHost, strconv.Itoa(rule.RemotePort))) + "\n")
		b.WriteString("\n[endpoints.network]\n")
		if rule.TCP {
			b.WriteString("no_tcp = false\n")
		} else {
			b.WriteString("no_tcp = true\n")
		}
		if rule.UDP {
			b.WriteString("use_udp = true\n")
		} else {
			b.WriteString("use_udp = false\n")
		}
	}
	if !strings.HasSuffix(b.String(), "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}

func HasEnabled(st model.State) bool {
	for _, rule := range st.Rules {
		if rule.Enabled {
			return true
		}
	}
	return false
}

func normalizeNS(in []string) []string {
	var out []string
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(item); err == nil {
			out = append(out, item)
			continue
		}
		out = append(out, net.JoinHostPort(item, "53"))
	}
	if len(out) == 0 {
		for _, item := range model.DefaultSettings().Nameservers {
			out = append(out, net.JoinHostPort(item, "53"))
		}
	}
	return out
}
