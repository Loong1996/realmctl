package workflow

import (
	"os"
	"path/filepath"
	"sort"
	"time"
)

type Usage struct {
	// A command resolving an existing incident keeps its original slot.
	// Only newly started jobs require additional recovery headroom.
	reserved, ownReserved int
	Projected             int `json:"projected_bytes"`
	OwnProjected          int `json:"app_projected_bytes"`
	OwnRecovery           int `json:"app_unresolved"`
	Waiting               int `json:"waiting"`

	Active        int            `json:"pending"`
	ActiveBytes   int            `json:"pending_bytes"`
	Recovery      int            `json:"unresolved"`
	RecoveryBytes int            `json:"unresolved_bytes"`
	Executing     int            `json:"executing"`
	Own           int            `json:"app_pending"`
	OwnBytes      int            `json:"app_pending_bytes"`
	Tenant        int            `json:"tenant_pending"`
	Keys          int            `json:"protected_keys"`
	AppKeys       int            `json:"app_keys"`
	Hour          int            `json:"created_last_hour"`
	Holds         int            `json:"reservations"`
	AppHolds      int            `json:"app_reservations"`
	History       int            `json:"history"`
	HistoryBytes  int            `json:"history_bytes"`
	ReceiptBytes  int            `json:"receipt_bytes"`
	Expired       int64          `json:"expired"`
	Duplicates    int64          `json:"duplicates"`
	ByApp         map[string]int `json:"pending_by_app"`
	Cleanup       Cleanup        `json:"cleanup"`
}

func (db *DB) count(now time.Time, app, tenant string) Usage {
	u := Usage{Expired: db.expired, Duplicates: db.duplicates, Cleanup: db.last, ByApp: map[string]int{}}
	for _, j := range db.jobs {
		own := j.App == app
		if own && j.Created.After(now.Add(-time.Hour)) {
			u.Hour++
		}
		for _, k := range j.Keys {
			if active(j.Status) || protected(j.Status) || k.Until.After(now) {
				u.Keys++
				if own {
					u.AppKeys++
				}
			}
		}
		if running(j.Status) {
			u.Executing++
			if !j.resolving {
				u.reserved++
				if own {
					u.ownReserved++
				}
			}
		}
		switch {
		case active(j.Status) && !j.resolving:
			if j.Status == "pending" {
				u.Waiting++
			}
			u.Active++
			u.ActiveBytes += j.Size
			u.Projected += j.Projected
			u.ByApp[j.App]++
			if own {
				u.Own++
				u.OwnBytes += j.Size
				u.OwnProjected += j.Projected
			}
			if j.Tenant == tenant {
				u.Tenant++
			}
			if j.held(now) && j.Status == "pending" {
				u.Holds += len(j.Holds)
				if own {
					u.AppHolds += len(j.Holds)
				}
			}
		case protected(j.Status) || j.resolving:
			if own {
				u.OwnRecovery++
			}
			u.Recovery++
			u.RecoveryBytes += j.Size
		case j.Compact:
			u.ReceiptBytes += j.Size
		default:
			u.History++
			u.HistoryBytes += j.Size
		}
	}
	return u
}
func (db *DB) Usage(now time.Time, app, tenant string) Usage {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.count(now, app, tenant)
}

func (db *DB) expireLocked(now time.Time) error {
	for id, v := range db.jobs {
		if (v.Status != "pending" && v.Status != "approved") || v.Expires.After(now) {
			continue
		}
		j, err := db.load(id)
		if err != nil {
			return err
		}
		j.Status, j.Updated, j.ReservedUntil = "expired", now, nil
		if err = db.save(&j, false); err != nil {
			return err
		}
		db.expired++
		if j.Approval && len(db.expirations) < 2048 {
			db.expirations = append(db.expirations, j.Summary)
		}
	}
	return nil
}

// Expiry can also be observed on admission, replay or a stale approval.
// Deliver those notifications after releasing the journal lock.
func (db *DB) TakeExpired() []Summary {
	db.mu.Lock()
	defer db.mu.Unlock()
	out := db.expirations
	db.expirations = nil
	return out
}
func (db *DB) Clean(now time.Time, all bool) (Cleanup, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.err != nil {
		return db.last, db.err
	}
	return db.cleanLocked(now, all)
}
func (db *DB) cleanLocked(now time.Time, all bool) (res Cleanup, err error) {
	res.At = now
	expired := db.expired
	defer func() { res.Expired = int(db.expired - expired); res.Failed = err != nil; db.last = res }()
	if err = db.expireLocked(now); err != nil {
		return
	}
	history := make([]jobIndex, 0)
	for _, v := range db.jobs {
		if !active(v.Status) && !protected(v.Status) {
			history = append(history, v)
		}
	}
	sort.Slice(history, func(i, j int) bool {
		if history[i].Updated.Equal(history[j].Updated) {
			return history[i].ID > history[j].ID
		}
		return history[i].Updated.After(history[j].Updated)
	})
	l := db.limits
	cutoff := now.Add(-time.Duration(l.Days) * 24 * time.Hour)
	byApp := map[string]int{}
	count, size := 0, 0
	for _, v := range history {
		if !v.Compact && !all && v.Updated.After(cutoff) && byApp[v.App] < l.HistoryApp && count < l.History && size+v.Size <= l.HistoryBytes {
			count++
			size += v.Size
			byApp[v.App]++
			continue
		}
		// Preserve the signature, exact original outcome and ownership for the
		// full replay window, even if an operator purges all visible history.
		live := false
		for _, key := range v.Keys {
			if key.Until.After(now) {
				live = true
				break
			}
		}
		if live {
			if v.Compact {
				continue
			}
			j, e := db.load(v.ID)
			if e != nil {
				return res, e
			}
			j.Compact = true
			j.Intent = Intent{}
			j.Plan = Plan{}
			j.Note = ""
			if err = db.save(&j, false); err != nil {
				return
			}
			res.Freed += int64(max(0, v.Size-db.jobs[v.ID].Size))
		} else {
			if e := os.Remove(filepath.Join(db.base, v.ID+".json")); e != nil {
				return res, ErrStore
			}
			delete(db.jobs, v.ID)
			res.Freed += int64(v.Size)
		}
		res.Removed++
	}
	return
}

func allowedTransition(from, to string) bool {
	switch from {
	case "pending":
		return to == "cancelled" || to == "rejected" || to == "approved" || to == "expired" || to == "conflict"
	case "approved":
		return to == "executing" || to == "failed" || to == "conflict" || to == "expired"
	case "executing":
		return to == "rolling_back" || to == "executing" || to == "partial" || to == "outcome_unknown" || to == "success" || to == "failed" || to == "conflict"
	case "rolling_back":
		return to == "rolling_back" || to == "rolled_back" || to == "rollback_failed" || to == "outcome_unknown"
	case "partial", "outcome_unknown", "rollback_failed":
		return to == "executing" || to == "rolling_back" || to == "archived" || to == "partial" || to == "outcome_unknown" || to == "success" || to == "failed" || to == "rollback_failed" || to == "rolled_back"
	}
	return false
}

// Change is compare-and-swap on one durable record. Handlers are never
// allowed to replace an intent when they post a decision.
func (db *DB) Change(id, expected string, now time.Time, fn func(*Job) error) (Job, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.err != nil {
		return Job{}, db.err
	}
	index, ok := db.jobs[id]
	if !ok || index.Compact {
		return Job{}, ErrMissing
	}
	if expected == "" || expected != index.Revision {
		return Job{}, ErrConflict
	}
	j, e := db.load(id)
	if e != nil {
		return Job{}, e
	}
	if (j.Status == "pending" || j.Status == "approved") && !j.Expires.After(now) {
		if err := db.expireLocked(now); err != nil {
			return Job{}, err
		}
		return Job{}, ErrExpired
	}
	if e = fn(&j); e != nil {
		return Job{}, e
	}
	if !allowedTransition(index.Status, j.Status) || j.ID != id || j.Boundary() != index.Boundary || index.Baseline != j.Baseline || index.IntentHash != j.IntentHash || Hash(j.Intent) != index.IntentHash {
		return Job{}, ErrStage
	}
	if j.Status == "approved" || j.Status == "executing" && index.Status != "executing" {
		if e = db.checkHeld(j, now); e != nil {
			return Job{}, e
		}
		u := db.count(now, j.App, j.Tenant)
		// Reserve one possible unknown outcome before a writer may issue
		// a device command. Otherwise simultaneous failures can overrun
		// the incident queue, even when admission itself is serialized.
		used, own := u.Recovery, u.OwnRecovery
		if j.Status == "executing" {
			used += u.reserved
			own += u.ownReserved
		}
		if !db.limits.recoveryAvailable(used, own) && !protected(index.Status) {
			return Job{}, ErrRecovery
		}
	}
	if j.Status != "pending" {
		j.ReservedUntil = nil
	}
	j.Updated = now
	if e = db.save(&j, false); e != nil {
		return Job{}, e
	}
	if !j.Active() && !j.Recoverable() {
		// A committed result stays committed even if secondary pruning fails.
		// The periodic sweep and the next admission retry it.
		_, _ = db.cleanLocked(now, false)
	}
	return j, nil
}

// Include the store's orphaned staging files in this sweep, unless another
// newer cleanup has already superseded its result.
func (db *DB) NoteCleanup(result Cleanup) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.last.At.Equal(result.At) {
		db.last = result
	}
}
