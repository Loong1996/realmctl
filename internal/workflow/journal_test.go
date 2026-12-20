package workflow

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
)

func sample(app string, n int) Job {
	changes := []ops.RuleEdit{{Action: "delete", ID: fmt.Sprint(n)}}
	in := Intent{Rules: []RuleGroup{{Server: "local", Changes: changes}}}
	return Job{Summary: Summary{App: app, Tenant: "one", Subject: "operator", Approval: true, Actions: 1, Servers: []string{"local"}},
		Identity: Identity{App: app, Tenant: "one", Generation: "first"}, Intent: in, IntentHash: Hash(in), Baseline: Hash("version"),
		Plan: Plan{Steps: []Step{{Server: "local", Batch: ops.RuleEdits{Changes: changes}}}, Claims: []Claim{{"local", 20000 + n}}}}
}
func tune(t *testing.T, db *DB, fn func(*Limits)) {
	t.Helper()
	l := db.Limits()
	rev := Hash(l)
	fn(&l)
	if err := db.SetLimits(l, rev); err != nil {
		t.Fatal(err)
	}
}
func put(t *testing.T, db *DB, j Job, now time.Time) Job {
	t.Helper()
	v, dup, err := db.Admit(j, Hash(j.IntentHash), j.IntentHash, now)
	if err != nil || dup {
		t.Fatal(err, dup)
	}
	return v
}
func transition(t *testing.T, db *DB, j Job, state string, now time.Time) Job {
	t.Helper()
	out, err := db.Change(j.ID, j.Revision, now, func(q *Job) error { q.Status = state; return nil })
	if err != nil {
		t.Fatal(j.Status, state, err)
	}
	return out
}
func TestAdmissionIsolationDuplicateAndExpiry(t *testing.T) {
	d := t.TempDir()
	db := Open(d)
	tune(t, db, func(l *Limits) { l.PerApp = 1; l.PerTenant = 2; l.Pending = 3; l.TTL = 90; l.Hold = 30 })
	now := time.Now().UTC()
	a := put(t, db, sample("a", 1), now)
	if _, _, e := db.Admit(sample("a", 3), "second", "c", now); !errors.Is(e, ErrQueue) {
		t.Fatal(e)
	}
	dup, yes, err := db.Admit(sample("a", 1), "alias", "def", now)
	if !yes || err != nil || dup.ID != a.ID || len(db.List()) != 1 {
		t.Fatal(dup, err)
	}
	if _, _, e := db.Admit(sample("a", 2), "alias", "different", now); e != ErrReuse {
		t.Fatal(e)
	}
	b := put(t, db, sample("b", 2), now)
	if _, _, e := db.Admit(sample("c", 4), "four", "d", now); e != ErrQueue {
		t.Fatal(e)
	}
	db = Open(d)
	if err = db.Err(); err != nil {
		t.Fatal(err)
	}
	if len(db.Held("local", "", now)) != 2 || len(db.Held("local", "", now.Add(31*time.Second))) != 0 {
		t.Fatal("bad hold TTL")
	}
	b = transition(t, db, b, "cancelled", now.Add(time.Second))
	if !b.Expires.Equal(now.Add(90*time.Second)) || len(db.Held("local", "", now.Add(2*time.Second))) != 1 {
		t.Fatal(b)
	}
	if _, _, err = db.Admit(sample("c", 1), "another", "sig", now); err != ErrReserved {
		t.Fatal(err)
	}
	later := now.Add(91 * time.Second)
	if result, err := db.Clean(later, false); err != nil || result.Expired != 1 {
		t.Fatal(result, err)
	}
	v, _, err := db.Replay("a", "alias", "def", later)
	if err != nil || v.Status != "expired" || v.ID != a.ID || db.Usage(later, "a", "one").Active != 0 {
		t.Fatal(v, err)
	}
	put(t, db, sample("a", 3), later)
}
func TestActiveStorageLimitsAndProtectedHistory(t *testing.T) {
	d := t.TempDir()
	db := Open(d)
	now := time.Now().UTC()
	tune(t, db, func(l *Limits) { l.HistoryApp = 2; l.History = 2; l.MaxActions = 1; l.HoldApp = 1; l.Hold = 300 })
	j := sample("a", 1)
	j.Plan.Steps[0].Batch.Changes = append(j.Plan.Steps[0].Batch.Changes, ops.RuleEdit{Action: "delete", ID: "second"})
	if _, _, err := db.Admit(j, "key", "sig", now); err != ErrCapacity {
		t.Fatal(err)
	}
	q := put(t, db, sample("a", 1), now)
	if _, _, err := db.Admit(sample("a", 2), "two", "sig", now); err != ErrReservation {
		t.Fatal(err)
	}
	transition(t, db, q, "rejected", now)
	for i := 2; i < 9; i++ {
		next := now.Add(time.Duration(i) * time.Second)
		r := put(t, db, sample("a", i), next)
		transition(t, db, r, "rejected", next)
	}
	if u := db.Usage(now, "a", "one"); u.History != 2 || u.ReceiptBytes == 0 {
		t.Fatal(u)
	}
	r := put(t, db, sample("b", 10), now)
	for _, state := range []string{"approved", "executing", "outcome_unknown"} {
		r = transition(t, db, r, state, now)
	}
	if _, err := db.Clean(now, true); err != nil {
		t.Fatal(err)
	}
	db = Open(d)
	if got, ok, e := db.Replay("a", Hash(q.IntentHash), q.IntentHash, now); e != nil || !ok || !got.Compact || got.ID != q.ID || got.Status != "rejected" {
		t.Fatal(got, ok, e)
	}
	if _, err := db.Clean(now.Add(31*24*time.Hour), true); err != nil {
		t.Fatal(err)
	}
	listing := db.List()
	if len(listing) != 1 || listing[0].ID != r.ID || db.Usage(now, "a", "one").Recovery != 1 {
		t.Fatal(listing)
	}
	if _, err := db.Get(q.ID); err != ErrMissing {
		t.Fatal(err)
	}
	db.free = func(string) (uint64, bool) { return 2 << 20, true }
	if _, _, e := db.Admit(sample("b", 11), "a", "b", now); e != ErrDisk {
		t.Fatal(e)
	}
	db.free = func(string) (uint64, bool) { return 1 << 30, true }
	tune(t, db, func(l *Limits) { l.ActiveBytes = 1024 })
	wide := sample("c", 12)
	wide.Plan.Impact = []string{strings.Repeat("a", 1500)}
	if _, _, e := db.Admit(wide, "a", "b", now); e != ErrBytes {
		t.Fatal(e)
	}
}
func TestJournalCASAndCorruptStorage(t *testing.T) {
	d := t.TempDir()
	db := Open(d)
	now := time.Now().UTC()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := db.Admit(sample("a", 1), "one", "sig", now); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	rows := db.List()
	if len(rows) != 1 {
		t.Fatal(len(rows))
	}
	v, err := db.Get(rows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	transition(t, db, v, "approved", now)
	if _, err = db.Change(v.ID, v.Revision, now, func(*Job) error { return nil }); err != ErrConflict {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(d, "workflows", v.ID+".json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if db = Open(d); db.Err() == nil || db.Ready() == nil {
		t.Fatal("accepted corrupt journal")
	}
}
func TestCatalogPersistenceAndBinding(t *testing.T) {
	dir := t.TempDir()
	db := Open(dir)
	r := model.Rule{ID: "demo", Name: "old", Created: "2026-12-19", ListenPort: 20443}
	err := db.Update(func(c *Catalog) error {
		c.Owners[Key("local", r.ID)] = Owner{App: "app", Created: r.Created, Fingerprint: Fingerprint(r)}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	db = Open(dir)
	r.Name = "new"
	if _, ok := db.Read().OwnerOf("local", r); !ok {
		t.Fatal("lost stable identity")
	}
	r.ListenPort++
	if _, ok := db.Read().OwnerOf("local", r); ok {
		t.Fatal("accepted drift")
	}
	if !integration.ObjectID.MatchString(integration.Random(16)) {
		t.Fatal("bad record identifier")
	}
}
