package workflow

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestCombinedHealthHistoryBounds(t *testing.T) {
	c := NewCatalog()
	l := DefaultLimits()
	now := time.Now().UTC()
	for _, large := range []bool{false, true} {
		history := map[string][]Sample{}
		code := "ok"
		if large {
			code = strings.Repeat("x", 1500)
		}
		for i := 0; i < 1000; i++ {
			id := fmt.Sprintf("%032x", i)
			path := Path{ID: id, Revision: Hash(id), TCP: true, Enabled: true}
			c.Paths[id] = path
			for j := 0; j < l.HealthHistory; j++ {
				s := Reading(path, now.Add(-time.Duration(j)*time.Minute), l)
				s.Code = code
				history[id] = append(history[id], s)
			}
		}
		estimate := TrimSamples(history, c, l, now)
		count := 0
		for id, rows := range history {
			count += len(rows)
			if len(rows) == 0 || rows[0].Path != id || !rows[0].At.Equal(now) {
				t.Fatal("lost latest reading")
			}
		}
		raw, err := json.Marshal(history)
		if err != nil || len(raw) > estimate || estimate > MaxSampleBytes || len(history) != len(c.Paths) || count > MaxSamples || (!large && count != MaxSamples) || (large && count >= MaxSamples) {
			t.Fatal("inconsistent global history limits", len(history), count, len(raw), estimate, err)
		}
		t.Logf("24,000 observations across 1,000 paths, retained %d in %d bytes", count, len(raw))
	}
}
