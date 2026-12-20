package api

import (
	"context"
	"sync"
	"time"

	"realmctl/internal/workflow"
)

// Only disjoint sets of devices may run concurrently. Within one server
// preserve admission order and leave both legacy edits and the worker on the
// same per-device lock. A stalled IX does not block another customer's fleet.
func (s *Server) workLoop(ctx context.Context) {
	retry := time.NewTicker(time.Minute)
	defer retry.Stop()
	var workers sync.WaitGroup
	defer workers.Wait()
	done := make(chan workflow.Summary, 32)
	running := map[string]bool{}
	devices := map[string]bool{}
	apps, tenants := map[string]int{}, map[string]int{}
	stalled := map[string]string{}
	interrupted := map[string]bool{}
	for _, row := range s.flows.Runnable() {
		if row.Status != "approved" {
			interrupted[row.ID] = true
		}
	}
	for ctx.Err() == nil {
		limits := s.flows.Limits()
		// Prioritize already issued work before approvals. Mark all devices
		// in an older waiting plan to avoid starving a multi-node plan.
		claimed := map[string]bool{}
		for _, row := range s.flows.Runnable() {
			if len(running) >= limits.Writers {
				break
			}
			if running[row.ID] || stalled[row.ID] == row.Revision {
				continue
			}
			skip := apps[row.App] >= limits.Concurrency || tenants[row.Tenant] >= limits.Concurrency*4
			for _, id := range row.Servers {
				if devices[id] || claimed[id] {
					skip = true
				}
				claimed[id] = true
			}
			if skip {
				continue
			}
			mode := "start"
			if row.Status != "approved" {
				j, e := s.flows.Get(row.ID)
				if e != nil || j.Revision != row.Revision {
					continue
				}
				mode = j.Command
				if interrupted[row.ID] || mode == "" {
					mode = "verify"
				}
			}
			delete(interrupted, row.ID)
			for _, id := range row.Servers {
				devices[id] = true
			}
			apps[row.App]++
			tenants[row.Tenant]++
			running[row.ID] = true
			workers.Add(1)
			go func(r workflow.Summary, how string) {
				defer workers.Done()
				s.executeJob(ctx, r.ID, how)
				select {
				case done <- r:
				case <-ctx.Done():
				}
			}(row, mode)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.workSignal:
		case <-retry.C:
			clear(stalled)
		case row := <-done:
			delete(running, row.ID)
			for _, id := range row.Servers {
				delete(devices, id)
			}
			apps[row.App]--
			if apps[row.App] == 0 {
				delete(apps, row.App)
			}
			tenants[row.Tenant]--
			if tenants[row.Tenant] == 0 {
				delete(tenants, row.Tenant)
			}
			if live, e := s.flows.Get(row.ID); e == nil && live.Active() {
				// A failed journal save must not turn into a tight loop or an
				// automatic resend. Retry only inspection of interrupted work.
				if live.Revision == row.Revision || live.Command == "" {
					stalled[row.ID] = live.Revision
					if live.Status != "approved" {
						interrupted[row.ID] = true
					}
				}
			}
		}
	}
}
