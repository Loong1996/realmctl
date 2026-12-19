package meter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/model"
)

// The opt-in metering table contains named counters only. There are no
// accept, drop, routing, marking, NAT, or ruleset-wide flush operations.
const table = "realmctl_meter"

func counterPlan(rules []model.Rule) string {
	var decl, in, out strings.Builder
	for _, rule := range rules {
		ip := net.ParseIP(rule.ListenAddr)
		if !rule.Enabled || ip == nil || rule.ListenPort < 1 || rule.ListenPort > 65535 || !rule.TCP && !rule.UDP {
			continue
		}
		port := rule.ListenPort
		fmt.Fprintf(&decl, " counter rx%d { }\n counter tx%d { }\n", port, port)
		fam := "ip6"
		if ip.To4() != nil {
			fam = "ip"
		}
		dst, src := fam+" daddr "+ip.String()+" ", fam+" saddr "+ip.String()+" "
		if ip.IsUnspecified() {
			dst, src = "", ""
			if fam == "ip" {
				dst, src = "meta nfproto ipv4 ", "meta nfproto ipv4 "
			}
		}
		for _, proto := range []string{"tcp", "udp"} {
			if proto == "tcp" && !rule.TCP || proto == "udp" && !rule.UDP {
				continue
			}
			fmt.Fprintf(&in, "  iifname != \"lo\" %s%s dport %d counter name rx%d\n", dst, proto, port, port)
			fmt.Fprintf(&out, "  oifname != \"lo\" %s%s sport %d counter name tx%d\n", src, proto, port, port)
		}
	}
	if decl.Len() == 0 {
		return ""
	}
	return "add table inet " + table + "\ndelete table inet " + table + "\ntable inet " + table + " {\n" + decl.String() +
		" chain incoming {\n  type filter hook input priority 20; policy accept;\n" + in.String() + " }\n" +
		" chain outgoing {\n  type filter hook output priority 20; policy accept;\n" + out.String() + " }\n}\n"
}

func parseNFT(raw []byte) (map[int]Bytes, error) {
	var doc struct {
		Entries []struct {
			Counter *struct {
				Name  string `json:"name"`
				Bytes uint64 `json:"bytes"`
				Table string `json:"table"`
			} `json:"counter"`
		} `json:"nftables"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[int]Bytes{}
	for _, entry := range doc.Entries {
		c := entry.Counter
		if c == nil || c.Table != table || len(c.Name) < 3 {
			continue
		}
		port, err := strconv.Atoi(c.Name[2:])
		if err != nil || port < 1 || port > 65535 {
			continue
		}
		v := out[port]
		switch c.Name[:2] {
		case "rx":
			v.RX = c.Bytes
		case "tx":
			v.TX = c.Bytes
		default:
			continue
		}
		out[port] = v
	}
	if len(out) == 0 {
		return nil, errors.New("未找到端口计数器")
	}
	return out, nil
}
func nft(ctx context.Context, in string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nft", args...)
	if in != "" {
		cmd.Stdin = strings.NewReader(in)
	}
	return cmd.Output()
}
func resetTable(ctx context.Context) error {
	_, err := nft(ctx, "add table inet "+table+"\ndelete table inet "+table+"\n", "-f", "-")
	return err
}
func (c *Collector) readCounters(ctx context.Context, want string) (map[int]Bytes, string) {
	if want == "" {
		if c.plan != "" {
			if resetTable(ctx) != nil {
				return nil, "无法清理计量表，请检查 nft 权限"
			}
			c.plan = ""
			c.previous = nil
		}
		return nil, ""
	}
	if want != c.plan {
		if _, err := nft(ctx, want, "-f", "-"); err != nil {
			return nil, "端口流量暂不可用，请确认已安装 nftables 并具有计量权限"
		}
		c.plan = want
		c.previous = nil
	}
	raw, err := nft(ctx, "", "-j", "list", "table", "inet", table)
	if err != nil {
		c.plan = ""
		return nil, "无法读取端口计量表，将重新创建"
	}
	result, err := parseNFT(raw)
	if err != nil {
		c.plan = ""
		return nil, "端口计数器不可用"
	}
	return result, ""
}
