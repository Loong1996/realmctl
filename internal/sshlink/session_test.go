package sshlink

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSessionInventoryAndJumpRestrictions(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	const dest = "127.0.0.1:8688"
	if _, err := DialSession(ctx, dir, "missing", dest); err == nil {
		t.Fatal("unregistered host")
	}
	edge, _, count, hop := sshFixture(t, "edge")
	auth := Credential{Password: "test-only pass with 空格"}
	if err := SaveProfile(dir, edge, auth, testView(t, dir).Revision, false); err != nil {
		t.Fatal(err)
	}
	pinned, _, err := PinRoute(ctx, dir, edge.Name)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"127.0.0.1:8687", "127.0.0.1:22", "0.0.0.0:8688", "other:8688"} {
		if _, err := DialSession(pinned, dir, edge.Name, bad); err == nil {
			t.Fatal("non-management address", bad)
		}
	}
	if count.Load() != 0 {
		t.Fatal("invalid target caused login")
	}
	if _, err := Dial(pinned, dir, edge.Name, dest); !errors.Is(err, ErrForwardDenied) {
		t.Fatal("target refusal was not identified", err)
	}
	end, _, last, _ := sshFixture(t, "target")
	end.Via = edge.Name
	if err := SaveProfile(dir, end, auth, testView(t, dir).Revision, false); err != nil {
		t.Fatal(err)
	}
	if _, err := DialSession(pinned, dir, edge.Name, dest); !errors.Is(err, ErrChanged) {
		t.Fatal("stale inventory accepted", err)
	}
	if _, err := Dial(ctx, dir, end.Name, dest); err == nil || errors.Is(err, ErrForwardDenied) {
		t.Fatal("jump refusal confused with target policy", err)
	}
	if _, err := DialSession(ctx, dir, end.Name, dest); err == nil || last.Load() != 0 {
		t.Fatal("direct route after jump refused")
	}
	hop.Store(int32(end.Port))
	c, err := DialSession(ctx, dir, end.Name, dest)
	if err != nil || last.Load() != 1 {
		t.Fatal("authorized command unavailable via jump", err)
	}
	c.Close()
}
