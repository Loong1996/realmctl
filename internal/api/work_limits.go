package api

import (
	"errors"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/workflow"
)

type accessCounts struct {
	Calls   int64 `json:"calls"`
	Limited int64 `json:"limited"`
	Denied  int64 `json:"denied"`
}
type windowBucket struct {
	tokens  float64
	updated time.Time
	active  int
	counts  accessCounts
}
type writeLimiter struct {
	mu      sync.Mutex
	buckets map[string]*windowBucket
	active  int
}
type bucketLimit struct {
	key   string
	scale int
}

func (l *writeLimiter) bucket(id string, now time.Time) *windowBucket {
	if l.buckets == nil {
		l.buckets = map[string]*windowBucket{}
	}
	if v := l.buckets[id]; v != nil {
		return v
	}
	if len(l.buckets) >= 4096 {
		for k, v := range l.buckets {
			if v.active == 0 && now.Sub(v.updated) > time.Hour {
				delete(l.buckets, k)
			}
		}
		if len(l.buckets) >= 4096 {
			return nil
		}
	}
	b := &windowBucket{updated: now, tokens: -1}
	l.buckets[id] = b
	return b
}
func (l *writeLimiter) stats() map[string]accessCounts {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]accessCounts{}
	for k, v := range l.buckets {
		if strings.HasPrefix(k, "app:") {
			out[k[4:]] = v.counts
		}
	}
	return out
}
func (l *writeLimiter) record(id string, code int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.bucket("app:"+id, time.Now())
	if b == nil {
		return
	}
	b.counts.Calls++
	if code == 429 {
		b.counts.Limited++
	}
	if code >= 400 {
		b.counts.Denied++
	}
}

// A weighted token bucket is checked at all boundaries before any credits
// are consumed. No secret, OAuth token, or claimed forwarding header is a key.
func (l *writeLimiter) acquire(now time.Time, limits workflow.Limits, p integration.Principal, addr string, weight int) (func(), bool) {
	source, _, e := net.SplitHostPort(addr)
	if e != nil || p.Source == "connector" {
		source = "channel:" + p.ID
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active >= limits.Writers {
		return nil, false
	}
	rows := []*windowBucket{}
	for _, boundary := range []bucketLimit{{"app:" + p.ID, 1}, {"tenant:" + p.Tenant, 4}, {"source:" + source, 8}, {"global", 16}} {
		b := l.bucket(boundary.key, now)
		if b == nil || b.active >= limits.Concurrency*boundary.scale {
			return nil, false
		}
		maximum := float64(limits.Burst * boundary.scale)
		if b.tokens < 0 {
			b.tokens = maximum
		}
		b.tokens = math.Min(maximum, b.tokens+max(0, now.Sub(b.updated).Minutes())*float64(limits.Minute*boundary.scale))
		b.updated = now
		if b.tokens < float64(weight) {
			return nil, false
		}
		rows = append(rows, b)
	}
	for _, b := range rows {
		b.tokens -= float64(weight)
		b.active++
	}
	l.active++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.active--
		for _, b := range rows {
			b.active--
		}
	}, true
}
func (v *externalRequest) admitWrite(actions int) (func(), bool) {
	l := v.server.flows.Limits()
	release, ok := v.server.writes.acquire(time.Now(), l, v.app, v.r.RemoteAddr, max(1, (actions+31)/32))
	if !ok {
		v.fail(429, "submission_rate_limited")
	}
	return release, ok
}

func flowCode(err error) int {
	switch {
	case errors.Is(err, workflow.ErrQueue), errors.Is(err, workflow.ErrBytes), errors.Is(err, workflow.ErrHourly), errors.Is(err, workflow.ErrKeys), errors.Is(err, workflow.ErrReservation), errors.Is(err, workflow.ErrRecovery):
		return 429
	case errors.Is(err, workflow.ErrDisk), errors.Is(err, workflow.ErrStore):
		return 507
	case errors.Is(err, workflow.ErrMissing):
		return 404
	case errors.Is(err, workflow.ErrConflict):
		return 412
	case errors.Is(err, workflow.ErrCapacity):
		return 413
	default:
		return 409
	}
}
func (v *externalRequest) flowError(err error) {
	status := flowCode(err)
	if status == 429 {
		l := v.server.flows.Limits()
		u := v.server.flows.Usage(time.Now(), v.app.ID, v.app.Tenant)
		v.server.publishEvent(v.app.ID, "capacity.warning", v.app.ID, "", "limited", nil, false, false)
		v.extra = map[string]any{"app_pending": u.Own, "pending_per_app": l.PerApp, "created_last_hour": u.Hour, "new_per_hour": l.Hour, "hint": "等待申请处理或过期，或取消不再需要的待审批申请"}
	}
	v.fail(status, err.Error())
}
func (v *externalRequest) usage() {
	v.audit.Action = "usage"
	if v.r.Method != http.MethodGet {
		v.method("GET")
		return
	}
	l := v.server.flows.Limits()
	u := v.server.flows.Usage(time.Now(), v.app.ID, v.app.Tenant)
	v.send(200, map[string]any{"pending": u.Own, "pending_bytes": u.OwnBytes, "pending_limit": l.PerApp, "reservations": u.AppHolds,
		"reservation_limit": l.HoldApp, "created_last_hour": u.Hour, "new_per_hour": l.Hour, "submissions_per_minute": l.Minute, "burst": l.Burst, "concurrency": l.Concurrency,
		"protected_keys": u.AppKeys, "activity": v.server.writes.stats()[v.app.ID], "max_actions": l.MaxActions, "max_paths": l.MaxPaths, "max_servers": l.MaxServers, "body_bytes": l.BodyBytes})
}
