// Package access contains checks shared by the ephemeral panel and private
// control listener. The external API has a separate credential format.
package access

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Accept a single bearer or the legacy local header, never both. Only
// requests without a credential header may fall back to a login form.
func Token(r *http.Request) (string, bool) {
	auth := r.Header.Values("Authorization")
	legacy := r.Header.Values("X-Realmctl-Token")
	switch {
	case len(auth)+len(legacy) == 0:
		return "", true
	case len(auth)+len(legacy) != 1:
		return "", false
	case len(legacy) == 1:
		return strings.TrimSpace(legacy[0]), false
	}
	kind, value, ok := strings.Cut(auth[0], " ")
	if !ok || !strings.EqualFold(kind, "Bearer") {
		return "", false
	}
	return strings.TrimSpace(value), false
}

const (
	window     = time.Minute
	maxSources = 4096
)

type record struct {
	count int
	until time.Time
}

// Failures is keyed by the direct TCP client. Forwarding headers are never
// trusted. Expired entries are reclaimed and address churn is bounded.
type Failures struct {
	mu     sync.Mutex
	byIP   map[string]record
	nextGC time.Time
}

func (l *Failures) attempt(r *http.Request, limit int, add bool, now time.Time) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.byIP == nil {
		l.byIP = make(map[string]record)
	}
	if !now.Before(l.nextGC) {
		for k, v := range l.byIP {
			if !now.Before(v.until) {
				delete(l.byIP, k)
			}
		}
		l.nextGC = now.Add(10 * time.Second)
	}
	rec, found := l.byIP[host]
	if !found && len(l.byIP) >= maxSources-1 {
		host = "overflow"
		rec = l.byIP[host]
	}
	if !now.Before(rec.until) {
		rec = record{until: now.Add(window)}
	}
	if rec.count >= limit {
		return false
	}
	if add {
		rec.count++
		l.byIP[host] = rec
	}
	return true
}
func (l *Failures) Blocked(r *http.Request, limit int) bool {
	return !l.attempt(r, limit, false, time.Now())
}
func (l *Failures) Failed(r *http.Request) { l.attempt(r, 1<<30, true, time.Now()) }
