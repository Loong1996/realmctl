package meter

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

// The compact checkpoint holds the cumulative changes since one specific
// snapshot. Offsets and their credits are committed together. Replacing the
// snapshot first is safe even if a crash leaves the old checkpoint on disk.
type recent struct {
	Base    string                       `json:"base"`
	At      time.Time                    `json:"at"`
	Devices map[string]nicSample         `json:"interfaces"`
	Last    map[string]map[string]uint64 `json:"last"`
	Delta   map[string]Bytes             `json:"delta"`
}

const recentFile = "traffic.recent.json"

func (c *Collector) recoverRecent() error {
	buf, err := readTraffic(filepath.Join(c.dir, recentFile), storage.TrafficDeltaBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var r recent
	if err := json.Unmarshal(buf, &r); err != nil {
		return err
	}
	if r.Base == "" || c.data.Generation == "" {
		return errors.New("missing traffic snapshot")
	}
	if r.Base != c.data.Generation {
		return nil
	}
	if r.At.IsZero() || len(r.Last) != len(c.data.Kernels) || r.Delta == nil {
		return errors.New("incomplete traffic checkpoint")
	}
	for name, last := range r.Last {
		if c.data.Kernels[name] == nil || last == nil {
			return errors.New("invalid traffic checkpoint")
		}
	}
	for key, delta := range r.Delta {
		c.record(r.At, key, delta, true)
	}
	c.data.Devices = r.Devices
	for name, last := range r.Last {
		c.data.Kernels[name].Last = last
	}
	c.pending = r.Delta
	return nil
}

func (c *Collector) persist() error { return c.persistAt(c.data.Updated) }
func (c *Collector) persistAt(at time.Time) (err error) {
	defer func() { c.failed.Store(err != nil) }()
	if c.loadErr {
		return errors.New("保留无法读取的原流量记录")
	}
	next := c.data
	next.Generation = model.NewToken()
	if at.IsZero() {
		at = time.Now()
	}
	next, raw, err := fitSnapshot(next, at, storage.TrafficSnapshotBytes)
	if err != nil {
		return err
	}
	if err = saveTraffic(c.dir, "traffic.json", raw, storage.TrafficSnapshotBytes); err != nil {
		return err
	}
	c.data = next
	c.pending = map[string]Bytes{}
	c.reconfigured = false
	_ = os.Remove(filepath.Join(c.dir, recentFile))
	return nil
}

// Keep the common write proportional to active rules, not 93 days of
// history. At midnight and when changing the plan, merge into a new base.
func (c *Collector) checkpoint(now time.Time) error {
	if c.loadErr {
		return errors.New("无法保存计量数据")
	}
	if c.reconfigured || c.last.IsZero() || c.baseTime.IsZero() || now.Before(c.baseTime) ||
		now.Sub(c.baseTime) >= 5*time.Minute || c.baseTime.Format("2006-01-02") != now.Format("2006-01-02") {
		c.pruneInactive()
		if err := c.persist(); err != nil {
			return err
		}
		c.baseTime = now
		return nil
	}
	r := recent{Base: c.data.Generation, At: now, Devices: c.data.Devices, Last: map[string]map[string]uint64{}, Delta: c.pending}
	for name, k := range c.data.Kernels {
		r.Last[name] = k.Last
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if len(raw) > storage.TrafficDeltaBytes {
		if err := c.persist(); err != nil {
			return err
		}
		c.baseTime = now
		return nil
	}
	return saveTraffic(c.dir, recentFile, raw, storage.TrafficDeltaBytes)
}

// Lifetime counters follow configured rules (even disabled ones) and quota
// references. Reclaim retired identities only after they leave BOTH windows.
// The server and NIC aggregates always retain their lifetime totals.
func (c *Collector) pruneInactive() {
	if len(c.data.Total) == 0 {
		return
	}
	keep := map[string]bool{"": true, bucket("server", ""): true}
	for _, rule := range c.lastRules {
		keep[rule.ID] = true
		keep[bucket("port", strconv.Itoa(rule.ListenPort))] = true
		keep[bucket("target", rule.RemoteHost)] = true
	}
	for _, q := range c.lastConfig.Quotas {
		keep[bucket(q.Scope, q.Ref)] = true
	}
	for _, l := range c.data.Kernels {
		for _, s := range l.Slots {
			for _, key := range s.keys() {
				keep[strings.TrimPrefix(key, ">")] = true
			}
		}
	}
	for _, history := range []map[string]map[string]Bytes{c.data.Monthly, c.data.Daily} {
		for _, values := range history {
			for k := range values {
				keep[strings.TrimPrefix(k, ">")] = true
			}
		}
	}
	for k := range c.data.Total {
		if !keep[strings.TrimPrefix(k, ">")] {
			delete(c.data.Total, k)
		}
	}
}
