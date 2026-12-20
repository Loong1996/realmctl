package workflow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/store"
)

const (
	MaxSamples     = 16000
	MaxSampleBytes = 16 << 20
)

type HopStatus struct {
	Hop     int    `json:"hop"`
	Code    string `json:"code"`
	Listen  string `json:"listen,omitempty"`
	Target  string `json:"target,omitempty"`
	Latency int64  `json:"latency_ms"`
}
type Sample struct {
	ID          string      `json:"sample_id"`
	Path        string      `json:"path_id"`
	Revision    string      `json:"revision"`
	State       string      `json:"status"`
	TCP         string      `json:"tcp"`
	UDP         string      `json:"udp"`
	At          time.Time   `json:"checked_at"`
	Until       time.Time   `json:"valid_until"`
	Latency     int64       `json:"latency_ms"`
	Successes   int         `json:"consecutive_successes"`
	Failures    int         `json:"consecutive_failures"`
	LastSuccess *time.Time  `json:"last_success,omitempty"`
	Code        string      `json:"code"`
	FailedHop   int         `json:"failed_hop,omitempty"`
	Entry       string      `json:"entry_tcp,omitempty"`
	EndToEnd    string      `json:"end_to_end,omitempty"`
	Hops        []HopStatus `json:"hops,omitempty"`
}

func Reading(row Path, now time.Time, l Limits) Sample {
	s := Sample{Path: row.ID, Revision: row.Revision, State: "unknown", At: now, Until: now.Add(time.Duration(l.Interval) * 2 * time.Second), Code: "not_checked", TCP: "disabled", UDP: "disabled"}
	if !now.IsZero() {
		s.ID = integration.Random(16)
	}
	if row.TCP {
		s.TCP = "unverified"
	}
	if row.UDP {
		s.UDP = "unverified"
	}
	if !row.Enabled {
		s.State, s.Code = "paused", "path_disabled"
	}
	return s
}
func (s Sample) Current(p Path, now time.Time) Sample {
	if s.ID == "" || s.Revision != p.Revision {
		v := Reading(p, time.Time{}, DefaultLimits())
		v.ID = ""
		v.Until = time.Time{}
		return v
	}
	if !s.Until.After(now) {
		s.State, s.Code = "unknown", "sample_expired"
		if p.TCP {
			s.TCP = "unknown"
		}
	}
	return s
}

// Resolve uses only conclusive data to mark outages. Unknown/expired
// management data can never satisfy an outage or recovery threshold.
func (s *Sample) Resolve(previous Sample, l Limits) {
	if previous.Revision != s.Revision {
		previous = Sample{}
	}
	s.LastSuccess = previous.LastSuccess
	if !s.At.Before(previous.Until) {
		previous = Sample{}
	}
	switch s.State {
	case "down":
		s.Failures = previous.Failures + 1
		if s.Failures < l.Failures {
			s.State = "degraded"
		}
	case "up":
		s.Successes = previous.Successes + 1
		at := s.At
		s.LastSuccess = &at
		if (previous.State == "down" || previous.Code == "recovering") && s.Successes < l.Successes {
			s.State, s.Code = "degraded", "recovering"
		}
		if s.Latency > int64(l.Timeout*3/4) {
			s.State, s.Code = "degraded", "slow"
		}
	}
}
func (db *DB) Samples() (map[string][]Sample, error) {
	if db.Err() != nil {
		return nil, ErrStore
	}
	var samples map[string][]Sample
	err := readJSON(db.base, "health.json", MaxSampleBytes, &samples)
	if os.IsNotExist(err) {
		return map[string][]Sample{}, nil
	}
	if err != nil || samples == nil || len(samples) > MaxPaths {
		return nil, ErrStore
	}
	count := 0
	for id, rows := range samples {
		count += len(rows)
		if !integration.ObjectID.MatchString(id) || len(rows) == 0 || len(rows) > 100 || count > MaxSamples {
			return nil, ErrStore
		}
		for _, row := range rows {
			if row.Path != id || row.Revision == "" || !integration.ObjectID.MatchString(row.ID) ||
				row.At.IsZero() || !row.At.Before(row.Until) || len(row.Hops) > MaxHops ||
				!slices.Contains([]string{"up", "down", "degraded", "unknown", "drift", "unverified", "paused"}, row.State) {
				return nil, ErrStore
			}
		}
	}
	return samples, nil
}

func (db *DB) SaveSamples(samples map[string][]Sample) error {
	raw, err := json.Marshal(samples)
	if err != nil || len(raw) > MaxSampleBytes {
		return ErrCapacity
	}
	// The health loop is the only writer of this independent file. Never
	// block catalog readers during serialization or a slow fsync.
	db.mu.RLock()
	err = db.ensure(len(raw))
	db.mu.RUnlock()
	if err != nil {
		return err
	}
	return store.WritePrivate(filepath.Join(db.base, "health.json"), raw)
}

// Remove deleted or changed paths and stale observations even when no new
// measurement has been requested. No JSON encoding is needed on idle sweeps.
func PruneSamples(samples map[string][]Sample, c Catalog, l Limits, now time.Time) bool {
	changed := false
	for id, rows := range samples {
		p, ok := c.Paths[id]
		n := 0
		for ok && n < len(rows) && n < l.HealthHistory && rows[n].Revision == p.Revision && now.Sub(rows[n].At) <= 30*24*time.Hour {
			n++
		}
		switch {
		case n == 0:
			delete(samples, id)
			changed = true
		case n < len(rows):
			samples[id] = slices.Clone(rows[:n])
			changed = true
		}
	}
	return changed
}

// Prefer one current reading per live path, then keep the newest historical
// observations. Both count and serialized size are bounded, even if the
// newest observation of every route would not fit. IDs are 32 hex digits.
func TrimSamples(samples map[string][]Sample, c Catalog, l Limits, now time.Time) int {
	PruneSamples(samples, c, l, now)
	type age struct {
		id    string
		index int
		at    time.Time
		size  int
	}
	var all []age
	for id, rows := range samples {
		for i, v := range rows {
			data, _ := json.Marshal(v)
			cost := len(data) + 1
			if i == 0 {
				cost += len(id) + 6
			}
			all = append(all, age{id, i, v.At, cost})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if (a.index == 0) != (b.index == 0) {
			return a.index == 0
		}
		if !a.at.Equal(b.at) {
			return a.at.After(b.at)
		}
		if a.id != b.id {
			return a.id < b.id
		}
		return a.index < b.index
	})
	size, count := 2, 0
	for _, v := range all {
		rows := samples[v.id]
		if len(rows) <= v.index {
			continue
		}
		if count >= MaxSamples || size+v.size > MaxSampleBytes {
			if v.index == 0 {
				delete(samples, v.id)
			} else {
				samples[v.id] = rows[:v.index]
			}
			continue
		}
		count++
		size += v.size
	}
	for id, rows := range samples {
		if cap(rows) > len(rows) {
			samples[id] = slices.Clone(rows)
		}
	}
	return size
}
