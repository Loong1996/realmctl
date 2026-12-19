package meter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"realmctl/internal/model"
)

func sampleRule() model.Rule {
	return model.Rule{ID: "1234", Created: "one", ListenAddr: "0.0.0.0", ListenPort: 8400, RemoteHost: "192.0.2.3", RemotePort: 443, TCP: true, Enabled: true}
}

func TestCounterIdentityAndAccounting(t *testing.T) {
	r := sampleRule()
	p := buildPlan([]model.Rule{r}, nil)
	if len(p.slots) != 2 {
		t.Fatal(p)
	}
	r.Name = "new display name"
	if !reflect.DeepEqual(p.slots, buildPlan([]model.Rule{r}, nil).slots) {
		t.Fatal("metadata edit reset counters")
	}
	next := r
	next.ID = "5678"
	next.ListenPort++
	shared := buildPlan([]model.Rule{r, next}, nil)
	if len(shared.slots) != 3 || !shared.shared[r.ID] || !shared.shared[next.ID] {
		t.Fatal(shared)
	}
	c := New(t.TempDir())
	c.increments = map[string]Bytes{}
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	l := newLedger()
	l.Slots = shared.slots
	sample := emptyReading()
	for k := range l.Slots {
		sample.raw["rx"+k] = 100
		sample.raw["tx"+k] = 30
	}
	c.collect(now, l, sample)
	c.collect(now, l, sample)
	if got := c.Series("server", "all", "combined").Total; got != (Bytes{300, 90}) {
		t.Fatal(got)
	}
	if got := c.Series("target", r.RemoteHost, "upstream").Total; got != (Bytes{100, 30}) {
		t.Fatal(got)
	}
	if got := c.Series("port", "8400", "upstream"); len(got.Days) != 0 {
		t.Fatal(got)
	}
	for k := range l.Slots {
		sample.raw["rx"+k] = 3
		sample.raw["tx"+k] += 2
	}
	c.collect(now, l, sample)
	if got := c.Series("rule", r.ID, "client").Total; got != (Bytes{103, 32}) || c.issue == "" {
		t.Fatal(got, c.issue)
	}
	r.Created = "replacement"
	for k := range buildPlan([]model.Rule{r}, nil).slots {
		if _, ok := p.slots[k]; ok {
			t.Fatal("reused counter after replacement", k)
		}
	}
	r.RemoteHost = "a.example"
	next.RemoteHost = "b.example"
	p = buildPlan([]model.Rule{r, next}, map[string][]string{"a.example": {"2001:db8::3"}, "b.example": {"2001:db8::3"}})
	if !p.ambiguous[r.RemoteHost] || !p.ambiguous[next.RemoteHost] {
		t.Fatal(p)
	}
	for _, s := range p.slots {
		if s.Upstream && (s.Target != "" || s.Rule != "" || s.Family != 6) {
			t.Fatal(s)
		}
	}
}

func TestAccountingDriversAndFamilies(t *testing.T) {
	r := sampleRule()
	r.ListenAddr = "::"
	r.RemoteHost = "2001:db8::33"
	r.UDP = true
	p := buildPlan([]model.Rule{r}, nil)
	families := splitPlan("iptables", p.slots)
	if len(families["iptables4"]) != 2 || len(families["iptables6"]) != 4 {
		t.Fatal(families)
	}
	before := emptyReading()
	for k := range p.slots {
		before.raw["rx"+k] = 23
		before.raw["tx"+k] = 13
	}
	nft := nftProgram(p.slots, before)
	for _, w := range []string{"ip6 saddr 2001:db8::33 tcp sport 443", "meta nfproto ipv4 udp dport 8400", "ip6 daddr 2001:db8::33 tcp dport 443"} {
		if !strings.Contains(nft, w) {
			t.Fatal(w, nft)
		}
	}
	if strings.Contains(nft, "add counter ") || strings.Contains(nft, "delete table ") || strings.Contains(nft, "flush table ") {
		t.Fatal(nft)
	}
	script, err := iptProgram(6, families["iptables6"], emptyReading())
	if err != nil || !strings.Contains(script.String(), "-p tcp -d 2001:db8::33 --dport 443") || strings.Contains(script.String(), "ACCEPT") {
		t.Fatal(err, script)
	}
	key := "rx8400_0123456789abcdef"
	save := "*mangle\n:RCTL_METER_IN - [0:0]\n:RCTL_METER_OUT - [0:0]\n:RM_" + key + " - [0:0]\n[1:4] -A INPUT ! -i lo -j RCTL_METER_IN\n[1:6] -A OUTPUT ! -o lo -j RCTL_METER_OUT\n[2:34567890123] -A RM_" + key + " -j RETURN\n[3:3] -A RM_other -j RETURN\nCOMMIT\n"
	info, err := parseSave([]byte(save))
	if err != nil || !info.ready || len(info.raw) != 1 || info.raw[key] != 34567890123 {
		t.Fatal(info, err)
	}
}

func TestCheckpointsCrashOrderingAndCorruption(t *testing.T) {
	now := time.Date(2026, 11, 27, 23, 59, 30, 0, time.Local)
	dir := t.TempDir()
	c := New(dir)
	c.increments = map[string]Bytes{}
	c.credit(now, "abc", Bytes{100, 15})
	if err := c.checkpoint(now); err != nil {
		t.Fatal(err)
	}
	c.last = now
	for i := 1; i <= 2; i++ {
		when := now.Add(time.Second * time.Duration(i))
		c.credit(when, "abc", Bytes{2, 5})
		if err := c.checkpoint(when); err != nil {
			t.Fatal(err)
		}
		r := New(dir)
		if got := r.data.Total["abc"]; r.loadErr || got.RX != uint64(100+i*2) || got.TX != uint64(15+i*5) {
			t.Fatal(i, got)
		}
	}
	path := filepath.Join(dir, recentFile)
	tail, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	next := now.Add(time.Minute)
	c.credit(next, "abc", Bytes{1, 8})
	if err = c.checkpoint(next); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, tail, 0600); err != nil {
		t.Fatal(err)
	}
	r := New(dir)
	v := r.Series("rule", "abc", "client")
	if r.loadErr || v.Total != (Bytes{105, 33}) || len(v.Days) != 2 || v.Days[1].TX != 8 {
		t.Fatal(v)
	}
	if err = os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	r = New(dir)
	if !r.loadErr || r.persist() == nil {
		t.Fatal("overwrote unreadable checkpoint")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "traffic.json")
	for _, body := range []string{`{`, `null`, `{"total":{},"daily":{},"monthly":{},"kernels":{"nft":null}}`} {
		if err = os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		r = New(dir)
		if !r.loadErr || r.persist() == nil {
			t.Fatal(body)
		}
		if b, _ := os.ReadFile(path); string(b) != body {
			t.Fatal("modified corrupt file")
		}
	}
	if err = os.WriteFile(path, []byte(`{"total":{"abc":{"rx":990}},"daily":{"2026-11-01":{"abc":{"rx":990}}},"monthly":{}}`), 0600); err != nil {
		t.Fatal(err)
	}
	r = New(dir)
	if r.loadErr || r.Report("abc").Days[0].RX != 990 {
		t.Fatal(r)
	}
}

func TestDomainAccountingLookup(t *testing.T) {
	r := sampleRule()
	r.RemoteHost = "relay.example"
	c := New(t.TempDir())
	st := model.NewState()
	st.Rules = []model.Rule{r, r}
	st.Settings.Metering = true
	calls := 0
	c.Lookup = func(ctx context.Context, host string, servers []string) ([]string, error) {
		calls++
		return []string{"192.0.2.44", "2001:db8::2"}, nil
	}
	now := time.Now()
	c.lookupTargets(context.Background(), now, st)
	c.lookupTargets(context.Background(), now.Add(time.Second), st)
	if calls != 1 || len(c.names[r.RemoteHost]) != 2 {
		t.Fatal(calls, c.names)
	}
	st.Settings.Nameservers = []string{"192.0.2.53"}
	c.Lookup = func(ctx context.Context, host string, servers []string) ([]string, error) {
		return nil, errors.New("no DNS")
	}
	c.lookupTargets(context.Background(), now.Add(time.Second), st)
	if !buildPlan(st.Rules, c.names).unresolved[r.ID] {
		t.Fatal("stale destination not marked missing")
	}
}

func TestCountersSurviveButRulesAreDetached(t *testing.T) {
	fixture := []byte(`{"nftables":[
        {"chain":{"table":"realmctl_meter","name":"incoming"}},
        {"chain":{"table":"realmctl_meter","name":"outgoing"}},
        {"counter":{"table":"realmctl_meter","name":"rx443_1234567812345678","bytes":99}},
        {"counter":{"table":"realmctl_meter","name":"tx443_1234567812345678","bytes":52}},
        {"rule":{"table":"realmctl_meter","chain":"incoming","expr":[{"counter":"rx443_1234567812345678"}]}}
    ]}`)
	r, err := parseCounters(fixture)
	slots := map[string]slot{"443_1234567812345678": {}}
	if err != nil || !r.ready || matches(r, slots) {
		t.Fatal(r, err)
	}
	r.refs["tx443_1234567812345678"] = 1
	if !matches(r, slots) {
		t.Fatal(r)
	}
	r.refs["tx443_1234567812345678"]++
	if matches(r, slots) {
		t.Fatal("duplicate hook")
	}
}

func TestPruneOnlyExpiredUnreferencedLifetimeTotals(t *testing.T) {
	c := New(t.TempDir())
	r := sampleRule()
	r.Enabled = false
	c.lastRules = []model.Rule{r}
	c.lastConfig.Quotas = []model.Quota{{Scope: "port", Ref: "9999"}, {Scope: "target", Ref: "quota.example"}}
	keep := []string{"", "@server", "@target/192.0.2.3", "@port/8400", "1234", "@port/9999", "@target/quota.example", "daily", "monthly"}
	for _, key := range append(keep, "expired") {
		c.data.Total[key] = Bytes{RX: 99}
		c.data.Total[leg(key, true)] = Bytes{TX: 88}
	}
	c.data.Daily["2026-12-01"] = map[string]Bytes{"daily": {RX: 9}}
	c.data.Monthly["2026-11"] = map[string]Bytes{">monthly": {TX: 8}}
	c.pruneInactive()
	for _, key := range keep {
		if c.data.Total[key].RX != 99 || c.data.Total[leg(key, true)].TX != 88 {
			t.Fatal(key, "lost usage")
		}
	}
	if len(c.data.Total) != 2*len(keep) {
		t.Fatal("retained orphan", c.data.Total)
	}
}
