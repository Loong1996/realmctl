package meter

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"realmctl/internal/model"
)

type Bytes struct {
	RX uint64 `json:"rx"`
	TX uint64 `json:"tx"`
}

func (b Bytes) add(inc Bytes) Bytes { return Bytes{b.RX + inc.RX, b.TX + inc.TX} }
func diff(cur, prev Bytes) Bytes {
	// Recreated interfaces or reset counters are a fresh baseline, never
	// subtract through zero and invent enormous traffic.
	if cur.RX < prev.RX || cur.TX < prev.TX {
		return Bytes{}
	}
	return Bytes{cur.RX - prev.RX, cur.TX - prev.TX}
}

type Flow struct {
	Total     Bytes   `json:"total"`
	RXSpeed   float64 `json:"rx_speed"`
	TXSpeed   float64 `json:"tx_speed"`
	Available bool    `json:"available"`
}
type Rule struct {
	Flow
	Listen string `json:"listen"`
	TCP    int    `json:"tcp_connections"`
	UDP    *int   `json:"udp_flows,omitempty"`
}
type Live struct {
	At      string          `json:"at"`
	Host    Flow            `json:"host"`
	Rules   map[string]Rule `json:"rules"`
	Enabled bool            `json:"enabled"`
	Problem string          `json:"problem,omitempty"`
}
type Point struct {
	Date string `json:"date"`
	Bytes
}
type Report struct {
	Live
	Days   []Point `json:"days"`
	Months []Point `json:"months"`
}
type disk struct {
	Total   map[string]Bytes            `json:"total"`
	Daily   map[string]map[string]Bytes `json:"daily"`
	Monthly map[string]map[string]Bytes `json:"monthly"`
}
type Collector struct {
	mu            sync.RWMutex
	dir           string
	data          disk
	view          Live
	last, flushed time.Time
	prevHost      Bytes
	hostReady     bool
	previous      map[int]Bytes
	plan          string
	loadErr       bool
}

func New(dir string) *Collector {
	c := &Collector{dir: dir}
	raw, err := os.ReadFile(filepath.Join(dir, "traffic.json"))
	if err == nil {
		if json.Unmarshal(raw, &c.data) != nil {
			c.loadErr = true
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		c.loadErr = true
	}
	if c.data.Total == nil {
		c.data.Total = map[string]Bytes{}
	}
	if c.data.Daily == nil {
		c.data.Daily = map[string]map[string]Bytes{}
	}
	if c.data.Monthly == nil {
		c.data.Monthly = map[string]map[string]Bytes{}
	}
	c.view.Rules = map[string]Rule{}
	return c
}

func addPeriod(series map[string]map[string]Bytes, date, id string, v Bytes, keep int) {
	if series[date] == nil {
		series[date] = map[string]Bytes{}
		if len(series) > keep {
			earliest := date
			for k := range series {
				if k < earliest {
					earliest = k
				}
			}
			delete(series, earliest)
			if date == earliest {
				return
			}
		}
	}
	series[date][id] = series[date][id].add(v)
}
func (c *Collector) record(now time.Time, id string, b Bytes, ready bool) Flow {
	v := Flow{Total: c.data.Total[id], Available: ready}
	if !ready {
		return v
	}
	addPeriod(c.data.Daily, now.Format("2006-01-02"), id, b, 93)
	addPeriod(c.data.Monthly, now.Format("2006-01"), id, b, 24)
	v.Total = v.Total.add(b)
	c.data.Total[id] = v.Total
	if elapsed := now.Sub(c.last).Seconds(); !c.last.IsZero() && elapsed > 0 {
		v.RXSpeed = float64(b.RX) / elapsed
		v.TXSpeed = float64(b.TX) / elapsed
	}
	return v
}
func (c *Collector) Snapshot() Live {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.view // views, including the rules map, are immutable once published
}
func (c *Collector) Report(id string) Report {
	c.mu.RLock()
	defer c.mu.RUnlock()
	points := func(series map[string]map[string]Bytes) []Point {
		out := []Point{}
		for date, data := range series {
			if b, ok := data[id]; ok {
				out = append(out, Point{date, b})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
		return out
	}
	return Report{c.view, points(c.data.Daily), points(c.data.Monthly)}
}
func (c *Collector) persist() error {
	if c.loadErr {
		return errors.New("保留无法读取的原流量记录")
	}
	raw, err := json.Marshal(c.data)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(c.dir, ".traffic-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(raw); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(c.dir, "traffic.json"))
}

// Sample is called by the single daemon sampler. Listener ownership and
// interface totals work without optional per-port counters.
func (c *Collector) Sample(ctx context.Context, st model.State, pid int) {
	if runtime.GOOS != "linux" {
		return
	}
	raw, _ := os.ReadFile("/proc/net/dev")
	host, ok := deviceData(raw)
	sockets, known := processSockets(pid)
	udp, udpKnown := udpCounts(st.Rules)
	plan := ""
	if st.Settings.Metering {
		plan = counterPlan(st.Rules)
	}
	counters, issue := c.readCounters(ctx, plan)
	now := time.Now()
	c.mu.Lock()
	defer c.mu.Unlock()
	view := Live{At: model.Stamp(now), Enabled: st.Settings.Metering, Problem: issue, Rules: map[string]Rule{}}
	view.Host = c.record(now, "", diff(host, c.prevHost), ok && c.hostReady)
	c.prevHost, c.hostReady = host, ok
	for _, r := range st.Rules {
		v := Rule{Listen: "unknown", TCP: -1}
		if !r.Enabled {
			v.Listen = "disabled"
		} else if pid <= 0 {
			v.Listen = "stopped"
		} else if known {
			s := sockets[r.ListenPort]
			if (!r.TCP || s.TCP) && (!r.UDP || s.UDP) {
				v.Listen = "ready"
			} else {
				v.Listen = "missing"
			}
			if r.TCP {
				v.TCP = s.Established
			}
			if r.UDP && udpKnown {
				n := udp[r.ListenPort]
				v.UDP = &n
			}
		}
		cur, have := counters[r.ListenPort]
		old, prev := c.previous[r.ListenPort]
		if !prev {
			old = Bytes{}
		}
		v.Flow = c.record(now, r.ID, diff(cur, old), have && r.Enabled)
		view.Rules[r.ID] = v
	}
	c.previous = counters
	c.last = now
	if now.Sub(c.flushed) >= 30*time.Second {
		if err := c.persist(); err != nil {
			view.Problem = "无法保存流量记录，请检查数据目录和 traffic.json"
		} else {
			c.flushed = now
		}
	}
	c.view = view
}
func (c *Collector) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.last.IsZero() {
		_ = c.persist()
	}
	if c.plan != "" {
		_ = resetTable(context.Background())
	}
}
