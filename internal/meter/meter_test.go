package meter

import (
	"realmctl/internal/model"
	"strings"
	"testing"
	"time"
)

func TestBytesOwnershipAndPolicy(t *testing.T) {
	data, ok := deviceData([]byte("lo: 100 0 0 0 0 0 0 0 100 0 0 0 0 0 0 0\neth0: 200 0 0 0 0 0 0 0 401 0 0 0 0 0 0 0\n"))
	if !ok || data.RX != 200 || data.TX != 401 {
		t.Fatal(data)
	}
	raw := []byte("0: 00000000:01BB 00000000:0000 0A 0 0 0 0 0 121\n1: 0100007F:01BB 0100007F:C000 01 0 0 0 0 0 122\n2: 00000000:0016 00000000:0000 0A 0 0 0 0 0 999\n")
	sockets := map[int]sockets{}
	socketData(raw, map[string]bool{"121": true, "122": true}, true, sockets)
	if !sockets[443].TCP || sockets[443].Established != 1 || sockets[22].TCP {
		t.Fatal(sockets)
	}
	p := counterPlan([]model.Rule{{Enabled: true, ListenPort: 443, ListenAddr: "::", TCP: true, UDP: true}, {ListenPort: 22, ListenAddr: "0.0.0.0", TCP: true}})
	if !strings.Contains(p, "tcp dport 443 counter name rx443") || !strings.Contains(p, "udp sport 443 counter name tx443") || strings.Contains(p, "port 22") || strings.Contains(p, " drop") {
		t.Fatal(p)
	}
	m, err := parseNFT([]byte(`{"nftables":[{"counter":{"name":"rx443","bytes":15,"table":"realmctl_meter"}},{"counter":{"name":"tx443","bytes":110,"table":"realmctl_meter"}}]}`))
	if err != nil || m[443].RX != 15 || m[443].TX != 110 {
		t.Fatal(err, m)
	}
}

func TestRolloverAndReset(t *testing.T) {
	c := New(t.TempDir())
	now := time.Date(2026, 12, 31, 23, 59, 58, 0, time.UTC)
	c.last = now.Add(-time.Second)
	f := c.record(now, "abc", Bytes{11, 30}, true)
	if f.RXSpeed != 11 {
		t.Fatal(f)
	}
	c.last = now
	c.record(now.Add(time.Second*5), "abc", Bytes{20, 21}, true)
	c.record(now, "", Bytes{180, 220}, true)
	c.Close()
	d := New(c.dir)
	r := d.Report("abc")
	if len(r.Days) != 2 || r.Days[0].RX != 11 || len(r.Months) != 2 || r.Months[1].Date != "2027-01" || d.data.Total["abc"].TX != 51 {
		t.Fatal(r)
	}
	if diff(Bytes{0, 0}, Bytes{1, 100}) != (Bytes{}) {
		t.Fatal("counter reset wrapped")
	}
	if len(d.Report("not-collected").Months) > 0 {
		t.Fatal("unavailable data must not show zero traffic")
	}
}
