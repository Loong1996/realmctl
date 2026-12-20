package api

import (
	"context"
	"slices"
	"sync"
)

// A blocked SSH device must not stop an unrelated application, approval or
// server. Only live callers occupy a slot. Ordered acquisition prevents a
// multi-server operation and a legacy single-server edit deadlocking.
type workLocks struct {
	mu    sync.Mutex
	slots map[string]*workSlot
}
type workSlot struct {
	token chan struct{}
	refs  int
}

func (l *workLocks) acquire(ctx context.Context, keys ...string) (func(), bool) {
	ordered := slices.Clone(keys)
	slices.Sort(ordered)
	ordered = slices.Compact(ordered)
	l.mu.Lock()
	if l.slots == nil {
		l.slots = map[string]*workSlot{}
	}
	active := make([]*workSlot, 0, len(ordered))
	for _, key := range ordered {
		record := l.slots[key]
		if record == nil {
			record = &workSlot{token: make(chan struct{}, 1)}
			l.slots[key] = record
		}
		record.refs++
		active = append(active, record)
	}
	l.mu.Unlock()
	taken := 0
	release := func() {
		for i := taken - 1; i >= 0; i-- {
			<-active[i].token
		}
		l.mu.Lock()
		for i, v := range active {
			v.refs--
			if v.refs == 0 {
				delete(l.slots, ordered[i])
			}
		}
		l.mu.Unlock()
	}
	for _, record := range active {
		select {
		case record.token <- struct{}{}:
			taken++
		case <-ctx.Done():
			release()
			return nil, false
		}
	}
	if ctx.Err() != nil {
		release()
		return nil, false
	}
	return release, true
}
