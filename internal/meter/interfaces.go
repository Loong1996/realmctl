package meter

import (
	"bufio"
	"bytes"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/model"
)

type Interface struct {
	Name     string `json:"name"`
	Virtual  bool   `json:"virtual"`
	Up       bool   `json:"up"`
	Selected bool   `json:"selected"`
}
type nicSample struct {
	Index    int  `json:"index"`
	Selected bool `json:"selected"`
	Bytes
}

func parseDevices(raw []byte) map[string]Bytes {
	out := map[string]Bytes{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		name, fields, found := strings.Cut(scanner.Text(), ":")
		name = strings.TrimSpace(name)
		if !found || name == "lo" || name == "" {
			continue
		}
		vals := strings.Fields(fields)
		if len(vals) < 16 {
			continue
		}
		rx, e1 := strconv.ParseUint(vals[0], 10, 64)
		tx, e2 := strconv.ParseUint(vals[8], 10, 64)
		if e1 == nil && e2 == nil {
			out[name] = Bytes{rx, tx}
		}
	}
	if scanner.Err() != nil {
		return nil
	}
	return out
}
func listInterfaces(cfg model.TrafficPolicy) ([]Interface, map[string]int) {
	devices, _ := net.Interfaces()
	ids := map[string]int{}
	out := []Interface{}
	for _, d := range devices {
		if d.Name == "lo" || d.Flags&net.FlagLoopback != 0 {
			continue
		}
		ids[d.Name] = d.Index
		target, err := filepath.EvalSymlinks(filepath.Join("/sys/class/net", d.Name))
		virtual := err == nil && strings.Contains(target, "/devices/virtual/net/")
		active := len(cfg.Interfaces) == 0 || slices.Contains(cfg.Interfaces, d.Name)
		if cfg.ExcludeVirtual && virtual {
			active = false
		}
		out = append(out, Interface{d.Name, virtual, d.Flags&net.FlagUp != 0, active})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, ids
}
func Interfaces(cfg model.TrafficPolicy) []Interface { out, _ := listInterfaces(cfg); return out }
func (c *Collector) sampleHost(now time.Time, cfg model.TrafficPolicy) bool {
	c.nicIssue = false
	cards, indexes := listInterfaces(cfg)
	raw, err := os.ReadFile("/proc/net/dev")
	if err != nil {
		c.nicIssue = true
		c.addProblem("无法读取网卡流量")
		return false
	}
	data := parseDevices(raw)
	next := map[string]nicSample{}
	var received Bytes
	ready, selected := false, 0
	for _, n := range cards {
		values, ok := data[n.Name]
		if !ok {
			continue
		}
		next[n.Name] = nicSample{indexes[n.Name], n.Selected, values}
		if n.Selected {
			selected++
		}
		prior, exists := c.data.Devices[n.Name]
		if exists && prior.Selected && (prior.Index != indexes[n.Name] || values.RX < prior.RX || values.TX < prior.TX) {
			c.nicIssue = true
			c.addProblem("网卡已重建或计数器已重置，部分流量可能缺失")
		}
		if !exists || prior.Index != indexes[n.Name] || !prior.Selected {
			continue
		}
		received = received.add(diff(values, prior.Bytes))
		ready = true
	}
	c.nicIssue = c.nicIssue || selected == 0 || selected < len(cfg.Interfaces)
	if selected < len(cfg.Interfaces) {
		c.addProblem("部分指定网卡不存在，流量统计不完整")
	}
	if selected == 0 && (cfg.ExcludeVirtual || len(cfg.Interfaces) > 0) {
		c.addProblem("未选中可用网卡，请核对统计范围")
	}
	c.data.Devices = next
	if ready {
		c.credit(now, "", received)
	}
	return ready && selected > 0
}
