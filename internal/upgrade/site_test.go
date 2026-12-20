package upgrade

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestServiceInvocationUsesOnlyActiveArguments(t *testing.T) {
	dir := "/srv/old ctl"
	exe := dir + "/realmctl\x00"
	for _, tc := range []struct{ args, env, want string }{
		{"serve", "", "/srv/old ctl/data"},
		{"serve\x00--data\x00/var/lib/old ctl", "", "/var/lib/old ctl"},
		{"--data\x00/var/lib/foo\x00serve\x00--api-listen\x00127.0.0.1:9667", "REALMCTL_DATA=/var/lib/bar", "/var/lib/foo"},
		{"serve", "IGNORED=any\x00REALMCTL_DATA=/data/node\x00", "/data/node"},
		{"serve\x00--data\x00../wrong", "", ""},
		{"serve\x00--data\x00/var/../etc", "", ""},
		{"serve\x00--data\x00/var\n/path", "", ""},
		{"serve\x00--unknown\x00value", "", ""},
		{"serve\x00--data\x00/ok\x00--data\x00/other", "", ""},
		{"panel", "", ""}, {"serve\x00--data", "", ""},
	} {
		got, e := invocation(dir, []byte(exe+tc.args+"\x00"), []byte(tc.env))
		if got != tc.want || (tc.want == "") != (e != nil) {
			t.Fatalf("args %q got %q,%v", tc.args, got, e)
		}
	}
	if _, e := invocation(dir, []byte("/usr/bin/wrapper\x00serve"), nil); e == nil {
		t.Error("accepted a wrapper")
	}
}
func testSite() Site {
	return Site{Dir: "/srv/old ctl", Data: "/var/lib/instance", Unit: Digest([]byte("unit")), Node: Digest([]byte("machine")), Stamp: Digest([]byte("snapshot")), PID: 55}
}
func TestAdoptionRequiresReviewedTarget(t *testing.T) {
	_, r := fixture(t)
	site := testSite()
	r.Site = &site
	r.Server = site.ID()
	if r.Check() == nil {
		t.Fatal("implicit takeover")
	}
	r.Claim = true
	r.Pair = "manage"
	if err := r.Check(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Request){
		"pair without review": func(r *Request) { r.Claim = false; r.Site.Registered = true },
		"role":                func(r *Request) { r.Pair = "admin" },
		"root":                func(r *Request) { r.Site.Dir = "/" },
		"different server":    func(r *Request) { r.Server = Digest([]byte("wrong")) },
		"public listener":     func(r *Request) { r.Site.Listen = "192.0.2.1:8688" },
		"wrong action":        func(r *Request) { r.Action = Rollback },
		"invalid seal":        func(r *Request) { r.Site.Stamp = "" },
		"no site":             func(r *Request) { r.Site = nil },
	} {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(r)
			var c Request
			if err := json.Unmarshal(b, &c); err != nil {
				t.Fatal(err)
			}
			change(&c)
			if c.Check() == nil {
				t.Fatal("accepted invalid request")
			}
		})
	}
	site.Peer = Digest([]byte("cert"))
	after := site
	after.PID++
	after.Stamp = Digest([]byte("new"))
	if !site.sameInstallation(after) {
		t.Fatal("restart invalidated binding")
	}
	after.Peer = ""
	if site.sameInstallation(after) {
		t.Fatal("lost original identity")
	}
}
func TestInspectionNeverReturnsConfiguration(t *testing.T) {
	raw, _ := json.Marshal(inspection{config: []byte("private"), unit: []byte("private")})
	if string(raw) != "{}" {
		t.Fatal("serialized private data")
	}
	if _, err := program(filepath.Join(t.TempDir(), "unrelated")); err == nil {
		t.Fatal("unknown program")
	}
}

func TestSiteReviewCannotDrift(t *testing.T) {
	_, r := fixture(t)
	s := testSite()
	s.Registered = true
	r.Site = &s
	r.Server = s.ID()
	view := Inspection{Site: s, Active: r.From}
	if err := (inspection{view: view}).verify(r); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Inspection){
		"pid":         func(i *Inspection) { i.Site.PID++ },
		"data":        func(i *Inspection) { i.Site.Data = "/other" },
		"service":     func(i *Inspection) { i.Site.Unit = Digest(nil) },
		"config":      func(i *Inspection) { i.Site.Stamp = Digest(nil) },
		"certificate": func(i *Inspection) { i.Site.Peer = Digest(nil) },
		"replaced":    func(i *Inspection) { i.Active.Hash = Digest(nil) },
		"interrupted": func(i *Inspection) { i.Interrupted = true },
	} {
		t.Run(name, func(t *testing.T) {
			c := view
			change(&c)
			if (inspection{view: c}).verify(r) == nil {
				t.Fatal("stale approval accepted")
			}
		})
	}
}

func TestAdoptedSnapshotsAndRecovery(t *testing.T) {
	tx, r := fixture(t)
	s := testSite()
	r.Site = &s
	r.Server = s.ID()
	r.Claim = true
	tx.snapshot = &inspection{config: []byte("old configuration"), unit: []byte("original unit")}
	config := filepath.Join(tx.root, "state.json")
	file(t, config, "live")
	old := r.From
	if out := tx.execute(context.Background(), r); out.State != "succeeded" {
		t.Fatal(out)
	}
	cfg := tx.path("config-" + old.Hash + ".json")
	unit := tx.path("unit-" + old.Hash + ".service")
	for name, value := range map[string]string{cfg: "old configuration", unit: "original unit", config: "live"} {
		b, e := os.ReadFile(name)
		if e != nil || string(b) != value {
			t.Fatal(name, e)
		}
		if name != config {
			st, e := os.Stat(name)
			if e != nil || st.Mode().Perm() != 0600 {
				t.Fatal("unprotected backup")
			}
		}
	}
	s.Registered = true
	r.Claim = false
	r.From, r.To = r.To, image("v0.6.0")
	tx.stage = t.TempDir()
	file(t, filepath.Join(tx.stage, "candidate"), r.To.Version)
	bad := r.To
	tx.restart = func(c context.Context, v string) error {
		if v == bad.Version {
			return errors.New("deliberate health failure")
		}
		return nil
	}
	if out := tx.execute(context.Background(), r); out.State != "rolled_back" || !matches(tx.program(), r.From) {
		t.Fatal(out)
	}
	if absent(cfg) || absent(unit) || !absent(tx.path("config-"+r.From.Hash+".json")) {
		t.Fatal("bad pruning")
	}
	tx.stage = t.TempDir()
	file(t, config, "changed while upgraded")
	r.To = old
	r.Action = Rollback
	if out := tx.execute(context.Background(), r); out.State != "succeeded" || !matches(tx.program(), old) {
		t.Fatal(out)
	}
	if raw, _ := os.ReadFile(config); string(raw) != "changed while upgraded" {
		t.Fatal("rollback overwrote data")
	}
	if !absent(cfg) || !absent(unit) {
		t.Fatal("retired snapshots retained")
	}
}

func TestCandidateStagingPreservesModeAndRefusesChanges(t *testing.T) {
	tx, r := fixture(t)
	src := t.TempDir()
	file(t, filepath.Join(src, "candidate"), "corrupt")
	if err := tx.prepareCandidate(src, r); err == nil {
		t.Fatal("corrupt candidate accepted")
	}
	if err := os.Chmod(tx.program(), 0750); err != nil {
		t.Fatal(err)
	}
	file(t, filepath.Join(src, "candidate"), r.To.Version)
	if err := tx.prepareCandidate(src, r); err != nil {
		t.Fatal(err)
	}
	if fi, e := os.Stat(filepath.Join(tx.stage, "candidate")); e != nil || fi.Mode().Perm() != 0750 {
		t.Fatal("mode changed")
	}
	tx.snapshot = &inspection{}
	if out := tx.execute(context.Background(), r); out.State != "failed" || !matches(tx.program(), r.From) {
		t.Fatal("switched without backup", out)
	}
}

func TestPairOnlyViaAvailableLoopback(t *testing.T) {
	for _, tc := range []struct {
		addr string
		ok   bool
	}{
		{"", true}, {"127.0.0.1:8688", true}, {"[::1]:9011", true}, {"[::]:8688", false},
		{"0.0.0.0:8688", false}, {"192.0.2.5:8688", false}, {"127.0.0.1:8687", false}, {"127.0.0.1:22", false}, {"127.0.0.1:bad", false},
	} {
		if (Site{Listen: tc.addr}).SupportsPair() != tc.ok {
			t.Fatal(tc.addr)
		}
	}
	if (Site{PortConflict: true}).SupportsPair() {
		t.Fatal("ignored listener conflict")
	}
}
