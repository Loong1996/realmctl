package meter

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"time"

	"realmctl/internal/storage"
	"realmctl/internal/store"
)

var errBudget = errors.New("流量记录达到容量上限，已保留原始数据和配额周期")

// Refuse an unbounded allocation or a symlink. A legacy file outside the
// budget must be retained for an operator, not silently replaced by zeros.
func readTraffic(path string, maxBytes int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxBytes || info.Size() < 1 {
		return nil, errBudget
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil || int64(len(b)) != info.Size() {
		return nil, errors.New("流量记录无法完整读取")
	}
	return b, nil
}

func saveTraffic(dir, name string, data []byte, limit int) error {
	if len(data) > limit {
		return errBudget
	}
	// The old file still exists while the replacement is written. Never
	// spend the manager's reserve on a periodic checkpoint.
	if avail, ok := storage.Free(dir); ok && avail < storage.ReserveBytes+uint64(len(data)) {
		return errors.New("数据目录余量不足")
	}
	return store.WritePrivate(filepath.Join(dir, name), data)
}

// A monthly reset can be up to 31 days old. Preserve a conservative 32
// calendar days, the current month, lifetime counters and raw kernel offsets.
// Only drop entire old buckets. Compute the removable size one bucket at a
// time, then measure the actual encoded file again before publication.
func fitSnapshot(next disk, now time.Time, limit int) (disk, []byte, error) {
	raw, err := json.Marshal(next)
	if err != nil || len(raw) <= limit {
		return next, raw, err
	}
	size := len(raw)
	raw = nil
	type period struct {
		day, key string
		month    bool
	}
	var eligible []period
	cut := now.AddDate(0, 0, -31).Format("2006-01-02")
	month := now.Format("2006-01")
	for k := range next.Daily {
		if k < cut {
			eligible = append(eligible, period{k, k, false})
		}
	}
	for k := range next.Gaps {
		if _, exists := next.Daily[k]; !exists && k < cut {
			eligible = append(eligible, period{k, k, false})
		}
	}
	for k := range next.Monthly {
		if k < month {
			eligible = append(eligible, period{k + "-31", k, true})
		}
	}
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].day < eligible[j].day })
	next.Daily = maps.Clone(next.Daily)
	next.Monthly = maps.Clone(next.Monthly)
	next.Gaps = maps.Clone(next.Gaps)
	for _, p := range eligible {
		if p.month {
			part, _ := json.Marshal(next.Monthly[p.key])
			size -= len(part)
			delete(next.Monthly, p.key)
		} else {
			if v, ok := next.Daily[p.key]; ok {
				part, _ := json.Marshal(v)
				size -= len(part)
				delete(next.Daily, p.key)
			}
			if v, ok := next.Gaps[p.key]; ok {
				part, _ := json.Marshal(v)
				size -= len(part)
				delete(next.Gaps, p.key)
			}
		}
		if size <= limit-limit/16 {
			break
		}
	}
	next.RolledAt = now.Format("2006-01-02")
	raw, err = json.Marshal(next)
	if err != nil {
		return disk{}, nil, err
	}
	if len(raw) > limit {
		return disk{}, nil, errBudget
	}
	return next, raw, nil
}

// CanGrow is checked on the target before admitting an API configuration
// that creates new metering identities. Reads and recovery stay available.
func (c *Collector) CanGrow() bool { return !c.failed.Load() }

// After a failed write the accounted deltas and offsets remain paired in
// memory. Retry that same state at a bounded rate before collecting more.
func (c *Collector) retry(now time.Time) bool {
	if c.loadErr {
		return false
	}
	if !c.failed.Load() {
		return true
	}
	if now.Before(c.retryAfter) {
		return false
	}
	c.retryAfter = now.Add(time.Minute)
	if err := c.persistAt(now); err != nil {
		return false
	}
	c.retryAfter = time.Time{}
	return true
}
