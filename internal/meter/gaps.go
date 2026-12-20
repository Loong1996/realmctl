package meter

import (
	"sort"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

// Do not hide an earlier gap just because today's probe succeeds. Use the
// same side and bucket keys as the byte history, without recording peers.
func (c *Collector) noteGaps(now time.Time, active model.State, p plan, ready bool) {
	date := now.Format("2006-01-02")
	mark := func(key string) {
		if c.data.Gaps == nil {
			c.data.Gaps = map[string]map[string]bool{}
		}
		if c.data.Gaps[date] == nil {
			c.data.Gaps[date] = map[string]bool{}
			if len(c.data.Gaps) > storage.TrafficDays {
				oldest := sortedKeys(c.data.Gaps)[0]
				delete(c.data.Gaps, oldest)
				if date == oldest {
					return
				}
			}
		}
		if !c.data.Gaps[date][key] {
			c.data.Gaps[date][key] = true
			c.reconfigured = true
		}
	}
	if c.nicIssue {
		mark("")
	}
	if !active.Settings.Metering {
		return
	}
	for _, r := range active.Rules {
		if !r.Enabled {
			continue
		}
		lost := !ready || c.kernelGap
		upstream := lost || p.unresolved[r.ID]
		if !upstream && !p.shared[r.ID] {
			continue
		}
		s := slot{Rule: r.ID, Target: r.RemoteHost, Port: r.ListenPort}
		for _, key := range s.keys() {
			if lost {
				mark(key)
			}
			// A shared tuple still has a precise server sum. It also
			// belongs to its target when all owners name the same host.
			if !upstream && (key == bucket("server", "") || key == bucket("target", s.Target) && !p.ambiguous[s.Target]) {
				continue
			}
			mark(leg(key, true))
		}
	}
}

func hasGap(keys map[string]bool, key, side string) bool {
	if side == "host" {
		return keys[""]
	}
	return (side != "upstream" && keys[key]) || (side != "client" && keys[leg(key, true)])
}
func (c *Collector) missingDays(key, side string) []string {
	var out []string
	for date, keys := range c.data.Gaps {
		if hasGap(keys, key, side) {
			out = append(out, date)
		}
	}
	sort.Strings(out)
	return out
}
