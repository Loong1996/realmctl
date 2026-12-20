package integration

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"realmctl/internal/model"
)

func TestRegistryPersistence(t *testing.T) {
	now := time.Now().UTC()
	dir := t.TempDir()
	d := Open(dir)
	a := Entry{Application: Application{Registration: Registration{Name: "service", Expires: now.Add(time.Hour), Grants: []Grant{{Server: "local", Scopes: []string{"servers:read", "rules:read"}}}}, ID: Random(16)}}
	if err := a.Validate(model.NewState(), now); err != nil {
		t.Fatal(err)
	}
	key := a.Rotate()
	if err := d.Update(func(s *State) error {
		s.Apps[a.ID] = a
		s.Operations["req"] = Operation{Receipt: Receipt{ID: "req", Created: now, Status: "pending"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Update(func(s *State) error { delete(s.Apps, a.ID); return ErrGrant }); err != ErrGrant {
		t.Fatal(err)
	}
	reopened := Open(dir)
	st := reopened.Read()
	if _, ok := st.Authenticate(key, "", now); !ok || st.Operations["req"].Status != "outcome_unknown" {
		t.Fatal("lost registry or replayed intent")
	}
	if _, ok := st.Authenticate(key, "", now.Add(time.Hour)); ok {
		t.Fatal("expired credential")
	}
	name := filepath.Join(dir, "integrations.json")
	if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("registry is not private")
	}
	if err := os.WriteFile(name, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if Open(dir).Update(func(*State) error { return nil }) != ErrUnavailable {
		t.Fatal("automatically overwrote corrupt state")
	}
}
func TestGrantIntersection(t *testing.T) {
	g := Grant{Server: "local", Scopes: []string{"servers:read", "rules:read", "rules:toggle"}, Rules: []string{"a", "b"}, Write: []string{"b"}}
	if validateGrant(g) != nil || !g.Sees("a") || g.Sees("c") || g.Allows("a", "rules:toggle") || !g.Allows("b", "rules:toggle") {
		t.Fatal(g)
	}
	g.Write = []string{"c"}
	if validateGrant(g) == nil {
		t.Fatal("accepted invisible write target")
	}
	g.Write = []string{}
	if validateGrant(g) == nil {
		t.Fatal("empty list grants all")
	}
	if ValidScopes([]string{"servers:read", "rules:write"}) {
		t.Fatal("accepted ambiguous edit rights")
	}
}

func TestPermanentOptInAndFiniteBounds(t *testing.T) {
	now := time.Now().UTC()
	st := model.NewState()
	reg := Registration{Name: "integration", Grants: []Grant{{Server: "local", Scopes: []string{"servers:read"}}}}
	for _, tc := range []struct {
		permanent bool
		end       time.Time
		ok        bool
	}{
		{false, time.Time{}, false}, {false, now, false}, {false, now.Add(-time.Second), false},
		{false, now.Add(366 * 24 * time.Hour), true}, {false, now.Add(366*24*time.Hour + time.Second), false},
		{true, now.Add(time.Hour), false}, {true, now, false}, {true, time.Time{}, true},
	} {
		reg.Permanent, reg.Expires = tc.permanent, tc.end
		if (reg.Validate(st, now) == nil) != tc.ok {
			t.Errorf("invalid lifetime check %+v", tc)
		}
	}
	if !reg.ValidAt(now.AddDate(500, 0, 0)) || reg.LimitDeadline(now) != now {
		t.Fatal("permanent application removed an operation deadline or expired")
	}
	reg.Permanent = false
	if reg.ValidAt(now) {
		t.Fatal("legacy missing expiry became a permanent grant")
	}
}
