package meter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

func TestTrimOnlyOutsideLiveQuotaWindow(t *testing.T) {
	dir := t.TempDir()
	c := New(dir)
	now := time.Date(2026, 12, 31, 18, 5, 0, 0, time.UTC)
	key := "@port/20789"
	for i := 0; i < 93; i++ {
		c.record(now.AddDate(0, 0, -i), key, Bytes{RX: 100, TX: 200}, true)
	}
	c.data.Gaps = map[string]map[string]bool{now.Format("2006-01-02"): {key: true}}
	before, _ := json.Marshal(c.data)
	limit := len(before) * 2 / 3
	reduced, actual, err := fitSnapshot(c.data, now, limit)
	if err != nil || len(actual) > limit || len(reduced.Daily) >= 93 || len(c.data.Daily) != 93 || reduced.Total[key] != c.data.Total[key] {
		t.Fatal(err, len(actual), limit)
	}
	for i := 0; i < 32; i++ {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		if reduced.Daily[day][key].RX != 100 {
			t.Fatal("current quota data removed", day)
		}
	}
	if !reduced.Gaps["2026-12-31"][key] || reduced.Monthly["2026-12"][key].TX != 6200 {
		t.Fatal("lost gap or monthly credit")
	}
	if _, raw, e := fitSnapshot(c.data, now, 256); e != errBudget || len(raw) > 0 || len(c.data.Daily) != 93 {
		t.Fatal("unsafe capacity handling")
	}
	if err = c.persist(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "traffic.json")
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = saveTraffic(dir, "traffic.json", saved, len(saved)-1); err != errBudget {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(path); err != nil || string(saved) != string(raw) {
		t.Fatal("overwrote active snapshot")
	}
}

func TestOverBudgetOrUnsafeTrafficFileBlocksNewIdentities(t *testing.T) {
	for _, file := range []string{"traffic.json", recentFile} {
		dir := t.TempDir()
		filename := filepath.Join(dir, file)
		if err := os.WriteFile(filename, nil, 0600); err != nil {
			t.Fatal(err)
		}
		limit := int64(storage.TrafficSnapshotBytes)
		if file == recentFile {
			limit = storage.TrafficDeltaBytes
		}
		if err := os.Truncate(filename, limit+1); err != nil {
			t.Fatal(err)
		}
		c := New(dir)
		if !c.loadErr || c.CanGrow() || c.persist() == nil || !storage.Inspect(dir).TrafficOversize {
			t.Fatal("oversized file accepted")
		}
		if fi, err := os.Stat(filename); err != nil || fi.Size() != limit+1 {
			t.Fatal("oversized input changed")
		}
	}
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "other"), filepath.Join(dir, "traffic.json")); err != nil {
		t.Skip(err)
	}
	if New(dir).CanGrow() {
		t.Fatal("followed symlink")
	}
}

func TestCheckpointRetryHasBoundedState(t *testing.T) {
	dir := t.TempDir()
	c := New(dir)
	now := time.Now()
	c.data.Updated = now
	c.creditForTest(now)
	if err := c.persist(); err != nil {
		t.Fatal(err)
	}
	c.failed.Store(true)
	c.retryAfter = now.Add(time.Minute)
	if c.retry(now) || !c.retry(now.Add(time.Minute)) || !c.CanGrow() {
		t.Fatal("checkpoint retry timing")
	}
	if got := New(dir).data.Total["a"].RX; got != 8 {
		t.Fatal(got)
	}
}

func (c *Collector) creditForTest(now time.Time) {
	c.increments = map[string]Bytes{}
	c.credit(now, "a", Bytes{RX: 8})
}

// The two payloads were written by the v0.3.0 collector (acebda3) for a
// synthetic port. Read the last delta once and preserve the live quota.
func TestUpgradeTrafficV030(t *testing.T) {
	d := t.TempDir()
	for _, name := range []string{"traffic.json", recentFile} {
		content, e := os.ReadFile(filepath.Join("testdata", "v030", name))
		if e != nil {
			t.Fatal(e)
		}
		if err := os.WriteFile(filepath.Join(d, name), content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	st := model.NewState()
	st.Traffic = &model.TrafficPolicy{Quotas: []model.Quota{{Scope: "port", Ref: "20001", Side: "combined", Direction: "both", ResetDay: 15, Action: "pause", Warn: 80, Bytes: 660}}}
	for i := 0; i < 3; i++ {
		c := New(d)
		if !c.CanGrow() {
			t.Fatal("legacy data unavailable")
		}
		totals := c.Series("port", "20001", "combined")
		if len(totals.Days) != 2 || len(totals.Months) != 2 || totals.Total.RX != 300 || totals.Total.TX != 420 {
			t.Fatal(totals)
		}
		usage := c.usage(now, st, plan{}, true)
		if len(usage) != 1 || usage[0].Used != 690 || !usage[0].Paused || usage[0].Incomplete {
			t.Fatal(usage)
		}
		if err := c.persist(); err != nil {
			t.Fatal(err)
		}
	}
}

// Reproduce the real 112 MiB threshold without small injected limits. The
// 93 dates deliberately share an immutable map so creating the fixture does
// not require retaining millions of separate Go objects.
func TestTrafficPhysicalLimit(t *testing.T) {
	if os.Getenv("REALMCTL_TEST_SIZES") != "1" {
		t.Skip("set REALMCTL_TEST_SIZES=1 for a real over-budget snapshot")
	}
	dir := t.TempDir()
	c := New(dir)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	row := map[string]Bytes{}
	for i := 0; i < 24000; i++ {
		row[fmt.Sprintf("@target/host-%05d.example.org", i)] = Bytes{123456789012, 987654321098}
	}
	for i := 0; i < storage.TrafficDays; i++ {
		c.data.Daily[now.AddDate(0, 0, -i).Format("2006-01-02")] = row
	}
	c.data.Total = row
	c.data.Updated = now
	encoded, _ := json.Marshal(row)
	minimum := len(encoded) * storage.TrafficDays
	if minimum < storage.TrafficSnapshotBytes {
		t.Fatal("fixture too small", minimum)
	}
	if err := c.persist(); err != nil {
		t.Fatal(err)
	}
	got := storage.Inspect(dir)
	days := len(c.data.Daily)
	if days < 32 || days >= storage.TrafficDays || got.TrafficBytes > storage.TrafficSnapshotBytes || got.TrafficOversize || c.data.RolledAt == "" {
		t.Fatal(days, got.TrafficBytes)
	}
	for i := 0; i < 32; i++ {
		if len(c.data.Daily[now.AddDate(0, 0, -i).Format("2006-01-02")]) != len(row) {
			t.Fatal("missing active period", i)
		}
	}
	if len(c.data.Total) != len(row) {
		t.Fatal("lost cumulative usage")
	}
	t.Logf("original daily payload >= %d bytes; retained %d days and %d cumulative keys in %d bytes", minimum, days, len(c.data.Total), got.TrafficBytes)
}
