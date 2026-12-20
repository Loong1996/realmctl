package workflow

import (
	"encoding/json"
	"path/filepath"
	"realmctl/internal/store"
	"time"
)

// Limits are manager settings, never selectable by a submitted operation.
type Limits struct {
	PerApp        int  `json:"pending_per_app"`
	PerTenant     int  `json:"pending_per_tenant"`
	Pending       int  `json:"pending"`
	ActiveBytes   int  `json:"active_bytes"`
	Recovery      int  `json:"recovery"`
	MaxPaths      int  `json:"paths_per_request"`
	MaxActions    int  `json:"actions_per_request"`
	MaxServers    int  `json:"servers_per_request"`
	BodyBytes     int  `json:"body_bytes"`
	TTL           int  `json:"pending_seconds"`
	HistoryApp    int  `json:"history_per_app"`
	History       int  `json:"history"`
	Days          int  `json:"history_days"`
	HistoryBytes  int  `json:"history_bytes"`
	Hold          int  `json:"reservation_seconds"`
	HoldApp       int  `json:"reservations_per_app"`
	HoldServer    int  `json:"reservations_per_server"`
	Holds         int  `json:"reservations"`
	Minute        int  `json:"submissions_per_minute"`
	Burst         int  `json:"burst"`
	Hour          int  `json:"new_per_hour"`
	Concurrency   int  `json:"app_concurrency"`
	Writers       int  `json:"global_writers"`
	Auto          bool `json:"auto_health"`
	Interval      int  `json:"check_seconds"`
	Timeout       int  `json:"timeout_ms"`
	Checks        int  `json:"check_concurrency"`
	CheckQueue    int  `json:"check_queue"`
	Failures      int  `json:"failure_threshold"`
	Successes     int  `json:"recovery_threshold"`
	HealthHistory int  `json:"samples_per_path"`
}

func DefaultLimits() Limits {
	return Limits{PerApp: 32, PerTenant: 128, Pending: 256, ActiveBytes: 32 << 20, Recovery: 64, MaxPaths: 50, MaxActions: 128, MaxServers: 12,
		BodyBytes: 256 << 10, TTL: 86400, HistoryApp: 1000, History: 5000, Days: 30, HistoryBytes: 64 << 20,
		HoldApp: 64, HoldServer: 256, Holds: 1024, Minute: 10, Burst: 5, Hour: 100, Concurrency: 2, Writers: 8,
		Interval: 300, Timeout: 3000, Checks: 4, CheckQueue: 128, Failures: 3, Successes: 2, HealthHistory: 24}
}
func (l Limits) Valid() bool {
	for _, a := range [][3]int{
		{l.PerApp, 1, 512}, {l.PerTenant, 1, 1024}, {l.Pending, 1, 2048}, {l.ActiveBytes, 1024, 128 << 20}, {l.Recovery, 1, 128},
		{l.MaxPaths, 1, 50}, {l.MaxActions, 1, 128}, {l.MaxServers, 1, 32}, {l.BodyBytes, 1024, 256 << 10}, {l.TTL, 60, 7 * 86400},
		{l.HistoryApp, 1, 5000}, {l.History, 1, 10000}, {l.Days, 1, 365}, {l.HistoryBytes, 1024, 256 << 20},
		{l.Hold, 0, 3600}, {l.HoldApp, 1, 1024}, {l.HoldServer, 1, 4096}, {l.Holds, 1, 8192},
		{l.Minute, 1, 360}, {l.Burst, 1, 60}, {l.Hour, 1, 1000}, {l.Concurrency, 1, 12}, {l.Writers, 1, 32},
		{l.Interval, 30, 86400}, {l.Timeout, 200, 10000}, {l.Checks, 1, 12}, {l.CheckQueue, 1, 512}, {l.Failures, 1, 10}, {l.Successes, 1, 10}, {l.HealthHistory, 1, 100},
	} {
		if a[0] < a[1] || a[0] > a[2] {
			return false
		}
	}
	return true
}
func (l Limits) recoveryAvailable(total, app int) bool {
	return total < l.Recovery && app < max(1, (l.Recovery+3)/4)
}

func (l Limits) Lifetime() time.Duration { return time.Duration(l.TTL) * time.Second }
func (db *DB) Limits() Limits            { db.mu.RLock(); defer db.mu.RUnlock(); return db.limits }
func (db *DB) SetLimits(l Limits, revision string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if !l.Valid() {
		return ErrCapacity
	}
	if revision != Hash(db.limits) {
		return ErrConflict
	}
	raw, _ := json.Marshal(l)
	if err := db.ensure(len(raw)); err != nil {
		return err
	}
	if store.WritePrivate(filepath.Join(db.base, "limits.json"), raw) != nil {
		return ErrStore
	}
	db.limits = l
	return nil
}
