package workflow

import "testing"

func TestConcurrentRoutesCannotCloseCycleOrClaimSameID(t *testing.T) {
	db := Open(t.TempDir())
	a := Path{ID: "one", ClientHost: "a.example.org", ClientPort: 20001, TCP: true,
		Hops: []Hop{{Server: "A", Port: 20001, Host: "b.example.org", Remote: 20001}}}
	b := Path{ID: "two", ClientHost: "b.example.org", ClientPort: 20001, TCP: true,
		Hops: []Hop{{Server: "B", Port: 20001, Host: "a.example.org", Remote: 20001}}}
	try := func(p Path) (*CatalogReservation, error) {
		return db.Reserve(Plan{Bindings: []BindingChange{{Action: "create", After: &p}}})
	}
	hold, err := try(a)
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Release()
	if _, err := try(b); err != ErrLoop {
		t.Fatalf("simultaneous reciprocal route accepted: %v", err)
	}
	c := b
	c.TCP, c.UDP = false, true
	other, err := try(c)
	if err != nil {
		t.Fatalf("disjoint protocols: %v", err)
	}
	other.Release()
	c.ID = a.ID
	if _, err := try(c); err != ErrConflict {
		t.Fatalf("duplicate path ID: %v", err)
	}
	hold.Release()
	next, err := try(b)
	if err != nil {
		t.Fatalf("claim survived release: %v", err)
	}
	next.Release()
	if len(db.running) != 0 {
		t.Fatal("leaked claims")
	}
}

func TestLoopThroughRelayAndNAT(t *testing.T) {
	c := NewCatalog()
	c.Profiles["IX"] = Profile{Addresses: []Address{{Host: "nat.example.org", Mapping: []Mapping{{Listen: 30101, Port: 40101}}}}}
	a := Path{ID: "edge", TCP: true, UDP: true, Hops: []Hop{
		{Server: "A", Port: 20000, Host: "10.0.0.1", Remote: 30101},
		{Server: "IX", Port: 30101, Host: "b.example.org", Remote: 20101},
	}}
	b := Path{ID: "second", ClientHost: "b.example.org", ClientPort: 20101, UDP: true, Hops: []Hop{
		{Server: "B", Port: 20101, Host: "192.0.2.1", Remote: 20102},
	}}
	d := Path{ID: "third", UDP: true, Hops: []Hop{{Server: "C", Listen: "192.0.2.1", Port: 20102, Host: "nat.example.org", Remote: 40101}}}
	c.Paths[a.ID], c.Paths[b.ID] = a, b
	check := func(p *Path, want error) {
		t.Helper()
		if err := c.CheckRouting([]BindingChange{{After: p}}, nil); err != want {
			t.Fatalf("got %v want %v", err, want)
		}
	}
	check(&d, ErrLoop)
	d.TCP, d.UDP = true, false
	check(&d, nil)
	d.UDP = true
	c.Paths[d.ID] = d
	fix := d
	fix.Hops = []Hop{{Server: "C", Listen: "192.0.2.1", Port: 20102, Host: "192.0.2.44", Remote: 443}}
	if err := c.CheckRouting([]BindingChange{{Before: &d, After: &fix}}, nil); err != nil {
		t.Fatal("repair blocked", err)
	}
	check(&Path{ID: "neutral", UDP: true, Hops: []Hop{{Server: "D", Port: 30300, Host: "192.0.2.10", Remote: 443}}}, nil)
}

func TestCycleThroughServerAddressWithoutInventory(t *testing.T) {
	c := NewCatalog()
	path := Path{ID: "first", TCP: true, ClientHost: "entry.example.org", ClientPort: 3030, Hops: []Hop{
		{Server: "entry", Listen: "0.0.0.0", Port: 3030, Host: "10.0.0.3", Remote: 3030},
		{Server: "relay", Listen: "0.0.0.0", Port: 3030, Host: "10.0.0.3", Remote: 3030},
	}}
	if err := c.CheckRouting([]BindingChange{{After: &path}}, nil); err != ErrLoop {
		t.Fatal("undetected relay loop", err)
	}
	path.Hops[1].Host = "other.example.org"
	c.Paths[path.ID] = path
	other := Path{ID: "second", TCP: true, ClientHost: "other.example.org", ClientPort: 3030, Hops: []Hop{
		{Server: "other", Listen: "0.0.0.0", Port: 3030, Host: "10.0.0.3", Remote: 3030},
	}}
	if err := c.CheckRouting([]BindingChange{{After: &other}}, nil); err != ErrLoop {
		t.Fatal("undetected shared loop", err)
	}
	other.TCP, other.UDP = false, true
	if err := c.CheckRouting([]BindingChange{{After: &other}}, nil); err != nil {
		t.Fatal(err)
	}
}
