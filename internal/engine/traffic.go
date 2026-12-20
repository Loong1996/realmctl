package engine

import (
	"context"
	"maps"

	"realmctl/internal/meter"
)

func pausedRules(view meter.Live) map[string]bool {
	out := map[string]bool{}
	for id, r := range view.Rules {
		if r.Paused {
			out[id] = true
		}
	}
	return out
}

// Serialize samples with listener reconciliation. Never apply an old snapshot
// taken before a concurrent API write swapped counters to the new owner.
func (e *Engine) SampleTraffic(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.Traffic == nil || ctx.Err() != nil {
		return
	}
	e.Traffic.Sample(ctx, e.Store.Snapshot(), e.status.processes()...)
	next := pausedRules(e.Traffic.Snapshot())
	changed := e.retryTraffic || !maps.Equal(next, e.suspended)
	if p, ok := e.Runner.(interface{ Exited() bool }); ok && p.Exited() {
		changed = true
	}
	if changed && ctx.Err() == nil {
		e.applyCurrentLocked(ctx)
	}
}
