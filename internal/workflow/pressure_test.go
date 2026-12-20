package workflow

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
	"realmctl/internal/store"
)

func TestUnknownKeyOutlivesReplayWindow(t *testing.T) {
	dir := t.TempDir()
	db := Open(dir)
	tune(t, db, func(l *Limits) { l.Recovery = 4 })
	now := time.Now().UTC()
	original := sample("sender", 1)
	j := put(t, db, original, now)
	j = transition(t, db, j, "approved", now)
	j = transition(t, db, j, "executing", now)
	if _, _, e := db.Admit(original, "another", "sig", now); e != ErrInFlight {
		t.Fatal("duplicate changed running intent", e)
	}
	j = transition(t, db, j, "outcome_unknown", now)
	if _, _, e := db.Admit(sample("sender", 2), "more", "sig", now); e != ErrRecovery {
		t.Fatal("per-app recovery budget ignored", e)
	}
	other := put(t, db, sample("other", 3), now)
	if other.ID == j.ID {
		t.Fatal("different application shared a job")
	}
	db = Open(dir)
	later := now.Add(90 * 24 * time.Hour)
	if _, e := db.Clean(later, true); e != nil {
		t.Fatal(e)
	}
	events := db.TakeExpired()
	if len(events) != 1 || events[0].ID != other.ID || len(db.TakeExpired()) != 0 {
		t.Fatal("invalid expiry notification")
	}
	if _, _, e := db.Admit(sample("sender", 12), Hash(j.IntentHash), "other", later); e != ErrReuse {
		t.Fatal(e)
	}
	if got, ok, e := db.Replay("sender", Hash(j.IntentHash), j.IntentHash, later); e != nil || !ok || got.Status != "outcome_unknown" {
		t.Fatal(ok, e)
	}
	if _, e := db.Change(j.ID, j.Revision, later, func(v *Job) error {
		v.Intent.Rules[0].Changes[0].ID = "different"
		v.Status = "archived"
		return nil
	}); e != ErrStage {
		t.Fatal("mutation permitted", e)
	}
	transition(t, db, j, "archived", later)
}

func TestCleanupPreservesUserStateAndJournals(t *testing.T) {
	dir := t.TempDir()
	state, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	err = state.Update(func(st *model.State) error {
		st.Rules = []model.Rule{{ID: "saved", ListenAddr: "0.0.0.0", ListenPort: 4100, RemoteHost: "192.0.2.8", RemotePort: 443, TCP: true}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	saved, _ := json.Marshal(state.Snapshot())
	db := Open(dir)
	now := time.Now().UTC()
	pending := put(t, db, sample("app", 1), now)
	waiting := put(t, db, sample("app", 2), now)
	for _, status := range []string{"approved", "executing"} {
		waiting = transition(t, db, waiting, status, now)
	}
	for i := 3; i < 18; i++ {
		item := sample("app", i)
		end := put(t, db, item, now)
		transition(t, db, end, "rejected", now)
	}
	if _, err = db.Clean(now, true); err != nil {
		t.Fatal(err)
	}
	next, e := store.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(next.Snapshot())
	if string(raw) != string(saved) {
		t.Fatal("cleanup changed real forwarding configuration")
	}
	db = Open(dir)
	for _, j := range []Job{pending, waiting} {
		got, e := db.Get(j.ID)
		if e != nil || got.Status != j.Status || got.Compact {
			t.Fatal("active journal evicted", e)
		}
	}
}

// Simulate 100 days with bursts, restarts and repeated requests. Use real
// private files and atomic writes, never a user's data directory.
func TestHundredDaysBounded(t *testing.T) {
	if os.Getenv("REALMCTL_TEST_SIZES") != "1" {
		t.Skip("set REALMCTL_TEST_SIZES=1 to run the 100-day queue test")
	}
	dir := t.TempDir()
	db := Open(dir)
	tune(t, db, func(l *Limits) {
		l.History = 90
		l.HistoryApp = 24
		l.Days = 12
		l.HistoryBytes = 64 << 10
		l.TTL = 300
		l.Hold = 60
	})
	start := time.Now().UTC()
	peakFiles := 0
	var peakBytes int64
	var first, final uint64
	var duplicates int
	for day := 0; day < 100; day++ {
		at := start.Add(time.Duration(day) * 24 * time.Hour)
		for i := 0; i < 60; i++ {
			now := at.Add(time.Duration(i) * 17 * time.Minute)
			in := sample(fmt.Sprint(i%4), day*60+i)
			j := put(t, db, in, now)
			for repeat := 0; repeat < 3; repeat++ {
				got, ok, e := db.Replay(j.App, Hash(in.IntentHash), in.IntentHash, now)
				if e != nil || !ok || got.ID != j.ID {
					t.Fatal(e, ok)
				}
				duplicates++
			}
			if i%7 != 0 {
				transition(t, db, j, "rejected", now)
			}
		}
		now := at.Add(18 * time.Hour)
		if _, e := db.Clean(now, false); e != nil {
			t.Fatal(e)
		}
		u := db.Usage(now, "", "")
		files, e := os.ReadDir(filepath.Join(dir, "workflows"))
		if e != nil {
			t.Fatal(e)
		}
		actual := storage.Inspect(dir)
		peakFiles = max(peakFiles, len(files))
		peakBytes = max(peakBytes, actual.WorkflowBytes)
		if u.Active != 0 || u.Holds != 0 || u.History > 90 || u.HistoryBytes > 64<<10 || actual.WorkflowBytes != int64(u.HistoryBytes+u.ReceiptBytes) || len(files) > 152 || len(db.jobs) > 151 {
			t.Fatalf("day %d: files %d, usage %+v", day, len(files), u)
		}
		db = Open(dir)
		if db.Err() != nil {
			t.Fatal(db.Err())
		}
		if day == 10 || day == 99 {
			runtime.GC()
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if day == 10 {
				first = m.HeapAlloc
			} else {
				final = m.HeapAlloc
			}
		}
	}
	if final > first+(12<<20) {
		t.Fatal("unexpected retained heap growth", first, final)
	}
	if _, e := db.Clean(start.Add(140*24*time.Hour), false); e != nil || len(db.jobs) != 0 {
		t.Fatal(e, len(db.jobs))
	}
	t.Logf("6000 intents, %d duplicate lookups, 100 reopens; peak files=%d, peak journal bytes=%d, live process heap day 11/day 100=%d/%d, after retention=%d", duplicates, peakFiles, peakBytes, first, final, len(db.jobs))
}

func TestCatalogRejectsSilentCorruption(t *testing.T) {
	dir := t.TempDir()
	db := Open(dir)
	if err := db.Update(func(c *Catalog) error {
		c.Profiles["local"] = Profile{AllowApps: true, Group: "one"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "workflows", "catalog.json")
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if Open(dir).Err() != nil {
		t.Fatal("valid catalog failed to open")
	}
	b = bytes.Replace(b, []byte("one"), []byte("two"), 1)
	if err := os.WriteFile(file, b, 0600); err != nil {
		t.Fatal(err)
	}
	db = Open(dir)
	if db.Err() == nil || db.Ready() == nil || db.Update(func(*Catalog) error { return nil }) == nil {
		t.Fatal("changed catalog accepted")
	}
}

func TestExecutionReservesExceptionSlotBeforeWrites(t *testing.T) {
	dir := t.TempDir()
	db := Open(dir)
	tune(t, db, func(l *Limits) { l.Recovery = 4 })
	now := time.Now().UTC()
	approve := func(app string, n int) Job {
		return transition(t, db, put(t, db, sample(app, n), now), "approved", now)
	}
	a := approve("one", 1)
	b := approve("one", 2)
	c := approve("two", 3)
	a = transition(t, db, a, "executing", now)
	try := func() {
		t.Helper()
		if _, err := db.Change(b.ID, b.Revision, now, func(q *Job) error { q.Status = "executing"; return nil }); err != ErrRecovery {
			t.Fatal("overcommitted exception slots", err)
		}
		for _, s := range db.Runnable() {
			if s.ID == b.ID {
				t.Fatal("worker would spin on a saturated app")
			}
		}
	}
	try()
	c = transition(t, db, c, "executing", now)
	a = transition(t, db, a, "partial", now)
	try()
	a, err := db.Change(a.ID, a.Revision, now, func(q *Job) error { q.Status = "executing"; q.Command = "verify"; return nil })
	if err != nil {
		t.Fatal("blocked reconciliation", err)
	}
	db = Open(dir)
	u := db.Usage(now, "one", "one")
	if u.Active != 2 || u.Executing != 2 || u.OwnRecovery != 1 || u.Recovery != 1 {
		t.Fatal(u)
	}
	try()
	transition(t, db, a, "success", now)
	transition(t, db, c, "outcome_unknown", now)
	transition(t, db, b, "executing", now)
}

func TestDefaultQueueBoundariesAndDrain(t *testing.T) {
	dir := t.TempDir()
	db := Open(dir)
	now := time.Now().UTC()
	makeJob := func(app, tenant string, n int) Job {
		j := sample(app, n)
		j.Tenant, j.Identity.Tenant = tenant, tenant
		return j
	}
	deny := func(app, tenant string) {
		t.Helper()
		if _, _, err := db.Admit(makeJob(app, tenant, 1000), "excess", "extra", now); err != ErrQueue {
			t.Fatalf("%s/%s over quota was not rejected: %v", tenant, app, err)
		}
	}
	var first Job
	for i := 0; i < 256; i++ {
		app, tenant := fmt.Sprint("app-", i/32), fmt.Sprint("tenant-", i/128)
		j := put(t, db, makeJob(app, tenant, i+1), now)
		if i == 0 {
			first = j
		}
		if i == 31 {
			deny(app, tenant)
		}
		if i == 127 {
			deny("another", tenant)
		}
	}
	deny("outsider", "fresh")
	db = Open(dir)
	u := db.Usage(now, "app-0", "tenant-0")
	if u.Active != 256 || u.Own != 32 || u.Tenant != 128 || u.Holds != 0 || u.Projected > db.Limits().ActiveBytes {
		t.Fatal(u)
	}
	res, err := db.Clean(now, true)
	if err != nil || res.Removed != 0 {
		t.Fatal("manual cleanup evicted pending work", res, err)
	}
	transition(t, db, first, "rejected", now.Add(time.Second))
	put(t, db, makeJob("outsider", "fresh", 1001), now.Add(2*time.Second))
	if u := db.Usage(now.Add(3*time.Second), "outsider", "fresh"); u.Active != 256 || u.Own != 1 || u.History != 1 {
		t.Fatal(u)
	}
	t.Logf("default admission stopped at 32/app, 128/tenant and 256 total; actual=%d reserved=%d", u.ActiveBytes, u.Projected)
}
