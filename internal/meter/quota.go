package meter

import (
	"fmt"
	"math/bits"
	"strconv"
	"time"

	"realmctl/internal/model"
)

type Usage struct {
	model.Quota
	Used       uint64 `json:"used"`
	Start      string `json:"period_start"`
	Reset      string `json:"next_reset"`
	Status     string `json:"status"`
	Paused     bool   `json:"paused"`
	Incomplete bool   `json:"incomplete,omitempty"`
}

func cycle(now time.Time, day int) (time.Time, time.Time) {
	at := func(m time.Month) time.Time {
		end := time.Date(now.Year(), m+1, 0, 0, 0, 0, 0, now.Location())
		return time.Date(now.Year(), m, min(max(1, day), end.Day()), 0, 0, 0, 0, now.Location())
	}
	m := now.Month()
	if now.Before(at(m)) {
		m--
	}
	return at(m), at(m + 1)
}
func (q Usage) Matches(r model.Rule) bool {
	switch q.Scope {
	case "server":
		return true
	case "port":
		return q.Ref == strconv.Itoa(r.ListenPort)
	case "target":
		return q.Ref == r.RemoteHost
	}
	return false
}
func (q Usage) Label() string {
	part := map[string]string{"host": "网卡", "client": "客户端侧", "upstream": "下一跳侧", "combined": "双侧合计"}[q.Side]
	part += " · " + map[string]string{"rx": "接收", "tx": "发送", "both": "收发"}[q.Direction]
	switch q.Scope {
	case "target":
		return "目标 " + q.Ref + " · " + part
	case "port":
		return "端口 " + q.Ref + " · " + part
	}
	return "服务器 · " + part
}
func (q Usage) Message() string {
	switch {
	case q.Paused:
		return q.Label() + " 流量超额，已暂停转发"
	case q.Status == "exceeded":
		return q.Label() + " 流量超额"
	case q.Status == "warning":
		return fmt.Sprintf("%s 流量已达到 %d%% 预警线", q.Label(), q.Warn)
	case q.Incomplete:
		return q.Label() + " 计量数据不完整"
	}
	return ""
}
func quantity(b Bytes, dir string) uint64 {
	switch dir {
	case "rx":
		return b.RX
	case "tx":
		return b.TX
	}
	sum, carry := bits.Add64(b.RX, b.TX, 0)
	if carry > 0 {
		return ^uint64(0)
	}
	return sum
}
func sumFor(m map[string]Bytes, key, side string) Bytes {
	switch side {
	case "host":
		return m[""]
	case "upstream":
		return m[leg(key, true)]
	case "combined":
		return m[key].add(m[leg(key, true)])
	}
	return m[key]
}
func (c *Collector) usage(now time.Time, st model.State, p plan, available bool) []Usage {
	charges := []Usage{}
	today := now.Format("2006-01-02")
	for _, q := range st.TrafficConfig().Quotas {
		start, end := cycle(now, q.ResetDay)
		v := Usage{Quota: q, Start: start.Format("2006-01-02"), Reset: end.Format(time.RFC3339), Status: "ok"}
		key := bucket(q.Scope, q.Ref)
		var b Bytes
		for date, items := range c.data.Daily {
			if date >= v.Start && date <= today {
				b = b.add(sumFor(items, key, q.Side))
			}
		}
		v.Used = quantity(b, q.Direction)
		v.Incomplete = c.loadErr
		for date, keys := range c.data.Gaps {
			if date >= v.Start && date <= today && hasGap(keys, key, q.Side) {
				v.Incomplete = true
				break
			}
		}
		if q.Side == "host" {
			if c.nicIssue {
				v.Incomplete = true
			}
		} else {
			for _, r := range st.Rules {
				if !v.Matches(r) || !r.Enabled {
					continue
				}
				if !available {
					v.Incomplete = true
				}
				if (q.Side == "upstream" || q.Side == "combined") && (p.unresolved[r.ID] || p.shared[r.ID] && q.Scope == "port" || p.ambiguous[r.RemoteHost] && q.Scope == "target") {
					v.Incomplete = true
				}
			}
		}
		if v.Used >= q.Bytes {
			v.Status = "exceeded"
		} else if v.Used >= (q.Bytes*uint64(q.Warn)+99)/100 {
			v.Status = "warning"
		}
		// Never clear an enforced cap merely because a counter read failed.
		// Alert-only policies never affect the forwarding configuration.
		v.Paused = q.Action == "pause" && v.Status == "exceeded"
		charges = append(charges, v)
	}
	return charges
}
func pauseMap(usage []Usage, rules []model.Rule) map[string]bool {
	paused := map[string]bool{}
	for _, q := range usage {
		if !q.Paused {
			continue
		}
		for _, r := range rules {
			if r.Enabled && q.Matches(r) {
				paused[r.ID] = true
			}
		}
	}
	return paused
}

// Effective returns a transient configuration. The saved switch continues to
// represent the operator's intention, including a manual disable during a cap.
func Effective(st model.State, live Live) model.State {
	if len(live.Quotas) == 0 {
		return st
	}
	off := pauseMap(live.Quotas, st.Rules)
	if len(off) > 0 {
		st.Rules = append([]model.Rule(nil), st.Rules...)
		for i := range st.Rules {
			if off[st.Rules[i].ID] {
				st.Rules[i].Enabled = false
			}
		}
	}
	return st
}
