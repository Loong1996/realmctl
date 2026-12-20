package workflow

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/store"
)

const (
	maxJobBytes   = 2 << 20
	maxLedger     = 16384
	maxKeysPerJob = 32
	maxKeysPerApp = 2048
	maxKeys       = 32768
)

var (
	ErrQueue       = errors.New("pending_limit")
	ErrBytes       = errors.New("queue_storage_limit")
	ErrHourly      = errors.New("hourly_limit")
	ErrKeys        = errors.New("idempotency_limit")
	ErrReuse       = errors.New("key_reused")
	ErrReserved    = errors.New("port_held")
	ErrReservation = errors.New("reservation_limit")
	ErrMissing     = errors.New("not_found")
	ErrInFlight    = errors.New("intent_in_progress")
	ErrStage       = errors.New("invalid_state")
	ErrRecovery    = errors.New("recovery_limit")
	ErrExpired     = errors.New("proposal_expired")
)

type jobIndex struct {
	resolving bool
	Projected int
	Summary
	Boundary, IntentHash, Baseline string
	Keys                           []Replay
	Holds                          []Claim
	Compact                        bool
	Size                           int
}

func (j jobIndex) held(now time.Time) bool {
	return j.Status == "pending" && j.ReservedUntil != nil && j.ReservedUntil.After(now) && j.Expires.After(now) ||
		j.Status == "approved" || j.Status == "executing" || j.Status == "rolling_back" || protected(j.Status)
}
func (j Job) index(size int) jobIndex {
	return jobIndex{resolving: j.Command != "" && running(j.Status), Projected: max(j.Projected, size), Summary: j.Summary, Boundary: j.Boundary(), IntentHash: j.IntentHash, Baseline: j.Baseline, Keys: j.Keys, Holds: j.Plan.Claims, Compact: j.Compact, Size: size}
}

type Cleanup struct {
	At      time.Time `json:"at"`
	Freed   int64     `json:"freed_bytes"`
	Removed int       `json:"removed"`
	Expired int       `json:"expired"`
	Failed  bool      `json:"failed"`
}

// The index contains no change bodies. Each update atomically publishes a
// single private record. Opening a manager rebuilds the bounded index.
func (db *DB) loadJobs() error {
	var l Limits
	if err := readJSON(db.base, "limits.json", 8192, &l); !os.IsNotExist(err) {
		if err != nil || !l.Valid() {
			return ErrStore
		}
		db.limits = l
	}
	entries, err := os.ReadDir(db.base)
	if err != nil {
		return ErrStore
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !integration.ObjectID.MatchString(id) {
			continue
		}
		info, err := e.Info()
		if err != nil || len(db.jobs) >= maxLedger {
			return ErrStore
		}
		j, err := db.load(id)
		if err != nil {
			return ErrStore
		}
		db.jobs[id] = j.index(int(info.Size()))
	}
	return nil
}
func (db *DB) load(id string) (Job, error) {
	var j Job
	if !integration.ObjectID.MatchString(id) {
		return j, ErrMissing
	}
	if err := readJSON(db.base, id+".json", maxJobBytes, &j); err != nil {
		return Job{}, ErrStore
	}
	if j.ID != id || j.App == "" || j.Status == "" || len(j.Keys) == 0 || len(j.Keys) > maxKeysPerJob || len(j.Servers) > 32 || len(j.Plan.Claims) > 128 || j.Created.IsZero() || j.Updated.IsZero() {
		return Job{}, ErrStore
	}
	expected := j.Revision
	j.Revision = ""
	if Hash(j) != expected || !j.Compact && Hash(j.Intent) != j.IntentHash {
		return Job{}, ErrStore
	}
	j.Revision = expected
	return j, nil
}
func (db *DB) Get(id string) (Job, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.err != nil {
		return Job{}, db.err
	}
	if _, ok := db.jobs[id]; !ok {
		return Job{}, ErrMissing
	}
	return db.load(id)
}
func (db *DB) List() []Summary {
	db.mu.RLock()
	defer db.mu.RUnlock()
	items := make([]Summary, 0, len(db.jobs))
	for _, v := range db.jobs {
		if !v.Compact {
			items = append(items, v.Summary)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Created.Equal(items[j].Created) {
			return items[i].ID > items[j].ID
		}
		return items[i].Created.After(items[j].Created)
	})
	return items
}
func (db *DB) Held(server, except string, now time.Time) map[int]bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	out := map[int]bool{}
	for id, j := range db.jobs {
		if id != except && j.held(now) {
			for _, r := range j.Holds {
				if r.Server == server {
					out[r.Port] = true
				}
			}
		}
	}
	return out
}
func (db *DB) match(app, key, signature string, now time.Time) (Job, bool, error) {
	for id, j := range db.jobs {
		if j.App != app {
			continue
		}
		for _, k := range j.Keys {
			if k.Hash == key && (active(j.Status) || protected(j.Status) || k.Until.After(now)) {
				if k.Signature != signature {
					return Job{}, false, ErrReuse
				}
				job, e := db.load(id)
				if e == nil {
					db.duplicates++
				}
				return job, true, e
			}
		}
	}
	return Job{}, false, nil
}
func (db *DB) Replay(app, key, signature string, now time.Time) (Job, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.err != nil {
		return Job{}, false, db.err
	}
	if err := db.expireLocked(now); err != nil {
		return Job{}, false, err
	}
	return db.match(app, key, signature, now)
}
func encode(j *Job) ([]byte, error) {
	j.Revision = ""
	j.Revision = Hash(j)
	raw, e := json.Marshal(j)
	if e != nil || len(raw) > maxJobBytes {
		return nil, ErrBytes
	}
	return raw, nil
}

func (db *DB) save(j *Job, newJob bool) error {
	raw, err := encode(j)
	if err != nil {
		return err
	}
	if newJob {
		if err = db.ensure(len(raw) + maxJobBytes); err != nil {
			return err
		}
	} else {
		if db.err != nil {
			return db.err
		}
		// Leave space for final receipts even when admissions are suspended.
		if free, ok := db.free(filepath.Dir(db.base)); !ok || free < uint64(len(raw)+(1<<20)) {
			return ErrDisk
		}
	}
	if err = store.WritePrivate(filepath.Join(db.base, j.ID+".json"), raw); err != nil {
		return ErrStore
	}
	// Keep the caller's mutable per-step state out of the shared index.
	idx := j.index(len(raw))
	idx.Servers = slices.Clone(idx.Servers)
	idx.Paths = slices.Clone(idx.Paths)
	idx.Keys = slices.Clone(idx.Keys)
	idx.Holds = slices.Clone(idx.Holds)
	db.jobs[j.ID] = idx
	return nil
}

// Admit validates all sizes, aggregate reservations and aliases under the
// same lock as persistence. An idempotent retry consumes no proposal slot.
func (db *DB) Admit(j Job, key, signature string, now time.Time) (Job, bool, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.err != nil {
		return Job{}, false, db.err
	}
	if err := db.expireLocked(now); err != nil {
		return Job{}, false, err
	}
	if len(db.jobs) >= maxLedger || db.last.Failed {
		if _, err := db.cleanLocked(now, false); err != nil {
			return Job{}, false, err
		}
	}
	if prev, ok, err := db.match(j.App, key, signature, now); ok || err != nil {
		return prev, ok, err
	}
	if j.App == "" || j.App != j.Identity.App || j.Tenant != j.Identity.Tenant || j.IntentHash == "" || j.Baseline == "" || key == "" || signature == "" {
		return Job{}, false, ErrStage
	}
	l := db.limits
	if !within(l, j) {
		return Job{}, false, ErrCapacity
	}
	totals := db.count(now, j.App, j.Tenant)
	if totals.AppKeys >= maxKeysPerApp || totals.Keys >= maxKeys {
		return Job{}, false, ErrKeys
	}
	alias := Replay{key, signature, now.Add(integration.Retention)}
	for id, row := range db.jobs {
		if row.IntentHash != j.IntentHash || row.Boundary != j.Boundary() || row.Baseline != j.Baseline || row.App != j.App ||
			(!active(row.Status) && !protected(row.Status)) {
			continue
		}
		// Attaching a new key to an executing job would race the executor's
		// compare-and-swap after a device write. Only pending proposals merge.
		if row.Status != "pending" || !j.Approval {
			return Job{}, false, ErrInFlight
		}
		if len(row.Keys) >= maxKeysPerJob {
			return Job{}, false, ErrKeys
		}
		prev, err := db.load(id)
		if err != nil {
			return Job{}, false, err
		}
		prev.Keys = append(prev.Keys, alias)
		if raw, e := encode(&prev); e != nil || totals.Projected+max(row.Projected, len(raw))-row.Projected > l.ActiveBytes || len(raw) > maxJobBytes {
			return Job{}, false, ErrBytes
		}
		err = db.save(&prev, true)
		if err == nil {
			db.duplicates++
		}
		return prev, true, err
	}
	if totals.Active >= l.Pending || totals.Own >= l.PerApp || totals.Tenant >= l.PerTenant {
		return Job{}, false, ErrQueue
	}
	if !l.recoveryAvailable(totals.Recovery, totals.OwnRecovery) {
		return Job{}, false, ErrRecovery
	}
	if totals.Hour >= l.Hour {
		return Job{}, false, ErrHourly
	}
	if len(db.jobs) >= maxLedger {
		return Job{}, false, ErrKeys
	}
	j.ID = integration.Random(16)
	j.Created, j.Updated, j.Expires = now, now, now.Add(l.Lifetime())
	j.Keys = []Replay{alias}
	j.Status = "approved"
	if j.Approval {
		j.Status = "pending"
		if l.Hold > 0 {
			until := now.Add(time.Duration(l.Hold) * time.Second)
			if until.After(j.Expires) {
				until = j.Expires
			}
			j.ReservedUntil = &until
		}
	}
	if err := db.checkHeld(j, now); err != nil {
		return Job{}, false, err
	}
	raw, err := encode(&j)
	j.Projected = projectedSize(j, len(raw))
	if err != nil || j.Projected > maxJobBytes || totals.OwnProjected+j.Projected > min(l.ActiveBytes, max(maxJobBytes, l.ActiveBytes/3)) || totals.Projected+j.Projected > l.ActiveBytes {
		return Job{}, false, ErrBytes
	}
	if err = db.save(&j, true); err != nil {
		return Job{}, false, err
	}
	return j, false, nil
}
func within(l Limits, j Job) bool {
	if len(j.Servers) == 0 || len(j.Servers) > l.MaxServers || j.Actions < 0 || j.Actions > l.MaxActions || j.PathCount < 0 || j.PathCount > l.MaxPaths || j.PathCount+j.Actions == 0 {
		return false
	}
	actions := 0
	for _, s := range j.Plan.Steps {
		actions += len(s.Batch.Changes)
	}
	raw, err := json.Marshal(j.Intent)
	return err == nil && len(raw) <= l.BodyBytes && len(j.Plan.Bindings) == j.PathCount && actions == j.Actions && len(j.Plan.Claims) <= l.MaxActions
}
func (db *DB) checkHeld(j Job, now time.Time) error {
	byServer := map[string]int{}
	own, total := 0, 0
	held := map[Claim]bool{}
	for id, row := range db.jobs {
		if id == j.ID || !row.held(now) {
			continue
		}
		for _, r := range row.Holds {
			held[r] = true
			if row.Status == "pending" {
				byServer[r.Server]++
				total++
				if row.App == j.App {
					own++
				}
			}
		}
	}
	for _, r := range j.Plan.Claims {
		if held[r] {
			return ErrReserved
		}
		if j.Status == "pending" && j.ReservedUntil != nil {
			byServer[r.Server]++
			own++
			total++
			if byServer[r.Server] > db.limits.HoldServer || own > db.limits.HoldApp || total > db.limits.Holds {
				return ErrReservation
			}
		}
	}
	return nil
}

// Matching active intents may re-use their own provisional ports while
// they are revalidated. All other active claims remain exclusive.
func (db *DB) Existing(who Identity, intentHash string) string {
	db.mu.RLock()
	defer db.mu.RUnlock()
	bound := Hash(who)
	for id, v := range db.jobs {
		if v.App == who.App && v.IntentHash == intentHash && v.Boundary == bound && v.Status == "pending" {
			return id
		}
	}
	return ""
}

func (db *DB) Visible(id string, who Identity) bool {
	db.mu.RLock()
	defer db.mu.RUnlock()
	v, ok := db.jobs[id]
	return ok && v.Boundary == Hash(who)
}

// Runnable only sorts the bounded active queue, never the entire history.
func (db *DB) Runnable() []Summary {
	db.mu.RLock()
	defer db.mu.RUnlock()
	var rows []Summary
	busy := 0
	byApp := map[string]int{}
	for _, j := range db.jobs {
		if protected(j.Status) || running(j.Status) {
			busy++
			byApp[j.App]++
		}
	}
	for _, j := range db.jobs {
		if running(j.Status) || j.Status == "approved" && db.limits.recoveryAvailable(busy, byApp[j.App]) {
			rows = append(rows, j.Summary)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if (a.Status == "approved") != (b.Status == "approved") {
			return b.Status == "approved"
		}
		if a.Created.Equal(b.Created) {
			return a.ID < b.ID
		}
		return a.Created.Before(b.Created)
	})
	return rows
}
