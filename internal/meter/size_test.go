package meter

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/storage"
)

// Reproduce the disk estimates in docs/operations.md using the actual
// ledger and checkpoint writer. No system counters or real rules are used.
func TestFullRetentionSizes(t *testing.T) {
	if os.Getenv("REALMCTL_TEST_SIZES") != "1" {
		t.Skip("set REALMCTL_TEST_SIZES=1 to measure retained traffic JSON")
	}

	for _, count := range []int{1, 10, 100, 500, 1000} {
		for _, hosts := range []int{1, count} {
			c := New(t.TempDir())
			now := time.Date(2026, 12, 19, 13, 14, 15, 0, time.UTC)
			keys := map[string]bool{"": true}
			for i := 0; i < count; i++ {
				n := i % hosts
				c.lastRules = append(c.lastRules, model.Rule{ID: fmt.Sprintf("%08x", i+1), Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 10000 + i, RemoteHost: fmt.Sprintf("10.66.%d.%d", n/250, n%250+1), RemotePort: 20000 + i, TCP: true, UDP: true})
			}
			plan := buildPlan(c.lastRules, nil)
			l := newLedger()
			l.Slots = plan.slots
			for k, s := range l.Slots {
				for _, a := range s.keys() {
					keys[a] = true
				}
				l.Last["rx"+k] = 123456789012
				l.Last["tx"+k] = 987654321098
			}
			c.data.Kernels["nft"] = l
			for k := range keys {
				c.data.Total[k] = Bytes{1234567890123, 9876543210987}
				for i := 0; i < storage.TrafficDays; i++ {
					addPeriod(c.data.Daily, now.AddDate(0, 0, -i).Format("2006-01-02"), k, Bytes{1234567890, 9876543210}, storage.TrafficDays)
				}
				for i := 0; i < storage.TrafficMonths; i++ {
					addPeriod(c.data.Monthly, now.AddDate(0, -i, 0).Format("2006-01"), k, Bytes{12345678901, 98765432109}, storage.TrafficMonths)
				}
			}
			c.data.Updated = now
			if err := c.checkpoint(now); err != nil {
				t.Fatal(err)
			}
			c.last = now
			for k := range keys {
				c.pending[k] = Bytes{1234567, 9876543}
			}
			if err := c.checkpoint(now.Add(time.Second * 3)); err != nil {
				t.Fatal(err)
			}
			a, err := os.Stat(filepath.Join(c.dir, "traffic.json"))
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.Stat(filepath.Join(c.dir, recentFile))
			if err != nil {
				t.Fatal(err)
			}
			r := storage.Inspect(c.dir)
			if r.TrafficBytes != a.Size()+b.Size() {
				t.Fatal("incomplete storage report")
			}
			t.Logf("%4d rules %4d hosts %6d histories %d bytes base + %d bytes latest = %.4f MiB\n", count, hosts, len(keys), a.Size(), b.Size(), float64(a.Size()+b.Size())/(1<<20))
			if count == 1 {
				break
			}
		}
	}
}
