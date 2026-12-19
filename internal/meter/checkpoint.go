package meter

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/store"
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
	buf, err := os.ReadFile(filepath.Join(c.dir, recentFile))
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

func (c *Collector) persist() error {
	if c.loadErr {
		return errors.New("保留无法读取的原流量记录")
	}
	next := c.data
	next.Generation = model.NewToken()
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err = store.WritePrivate(filepath.Join(c.dir, "traffic.json"), raw); err != nil {
		return err
	}
	c.data.Generation = next.Generation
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
	return store.WritePrivate(filepath.Join(c.dir, recentFile), raw)
}
