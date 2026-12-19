package model

import (
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
)

func addr(host string, port int) string { return net.JoinHostPort(host, strconv.Itoa(port)) }
func stateText(b bool) string {
	if b {
		return "启用"
	}
	return "停用"
}
func ruleText(r Rule, values map[string]string) string {
	p := "TCP"
	if r.TCP && r.UDP {
		p = "TCP+UDP"
	} else if r.UDP {
		p = "UDP"
	}
	policy := "全局"
	if r.Policy == "selected" {
		names := []string{}
		for _, id := range r.SourceIDs {
			names = append(names, values[id])
		}
		policy = "指定来源 " + strings.Join(names, "、")
		if len(names) == 0 {
			policy = "拒绝外部来源"
		}
	}
	return strings.Join([]string{r.Name, addr(r.ListenAddr, r.ListenPort) + " → " + addr(r.RemoteHost, r.RemotePort), p, stateText(r.Enabled), policy}, " · ") + remarkText(r.Remark)
}
func remarkText(v string) string {
	if v == "" {
		return ""
	}
	return " · " + v
}

type row struct{ kind, label, value string }

func fields(cfg Config) (map[string]row, []string) {
	m := map[string]row{}
	var keys []string
	add := func(id, k, l, v string) { keys = append(keys, id); m[id] = row{k, l, v} }
	values := map[string]string{}
	for _, a := range cfg.Allows {
		scope := "全局"
		if a.Scoped {
			scope = "仅指定规则"
		}
		values[a.ID] = a.Value
		add("a"+a.ID, "来源", a.Value, a.Value+" · "+scope+" · "+stateText(a.Enabled)+remarkText(a.Remark))
	}
	for _, r := range cfg.Rules {
		add("r"+r.ID, "转发", r.Name, ruleText(r, values))
	}
	var hosts []string
	for host := range cfg.Targets {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	for _, host := range hosts {
		item := cfg.Targets[host]
		add("t"+host, "目标", host, item.Name+remarkText(item.EntryHost))
	}
	s := cfg.Settings
	add("host", "设置", "对外访问地址", s.EntryHost)
	add("dns", "设置", "DNS 服务器", strings.Join(s.Nameservers, " "))
	add("interval", "设置", "解析间隔", strconv.Itoa(s.DNSIntervalSec))
	add("tcp", "设置", "TCP 超时", strconv.Itoa(s.TCPTimeout))
	add("udp", "设置", "UDP 超时", strconv.Itoa(s.UDPTimeout))
	add("log", "设置", "日志级别", s.LogLevel)
	return m, keys
}

func Compare(a, b Config) []Difference {
	prev, keys := fields(a)
	next, after := fields(b)
	for _, k := range after {
		if _, exists := prev[k]; !exists {
			keys = append(keys, k)
		}
	}
	out := []Difference{}
	for _, k := range keys {
		l, r := prev[k], next[k]
		if l == r {
			continue
		}
		item := r
		if r.kind == "" {
			item = l
		}
		out = append(out, Difference{Kind: item.kind, Label: item.label, Before: l.value, After: r.value})
	}
	return out
}

func Summary(diff []Difference) string {
	if len(diff) == 0 {
		return "配置未变更"
	}
	first := diff[0]
	name := first.Kind + " " + first.Label
	if len(diff) > 1 {
		return fmt.Sprintf("%s 等 %d 项", name, len(diff))
	}
	return name
}
