package sshlink

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPinnedJumpBothLegs(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "test data")
	front, ix := "ops@edge:2222", "root@[2001:db8::7]:6022"
	if err := UpdateInventory(dir, []string{front, ix, "edge-b", "ix-b", "none"}, false); err != nil {
		t.Fatal(err)
	}
	plan := func() InventoryView {
		v, e := Routes(dir)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	rev := plan().Revision
	for _, end := range [][2]string{{ix, ix}, {ix, "unlisted"}, {"unlisted", front}, {ix, "none"}, {ix, "-oProxyCommand=nil"}} {
		if err := SetJump(dir, end[0], end[1], rev); err == nil {
			t.Fatal(end)
		}
	}
	if err := SetJump(dir, ix, front, rev); err != nil {
		t.Fatal(err)
	}
	if err := SetJump(dir, ix, "", rev); !errors.Is(err, ErrChanged) {
		t.Fatal("stale change", err)
	}
	if err := SetJump(dir, "ix-b", ix, plan().Revision); err == nil {
		t.Fatal("nested target allowed")
	}
	if err := SetJump(dir, front, "edge-b", plan().Revision); err == nil {
		t.Fatal("nested jump allowed")
	}
	if err := SetJump(dir, "ix-b", "edge-b", plan().Revision); err != nil {
		t.Fatal(err)
	}
	if len(plan().Jumps) != 2 {
		t.Fatal("independent bindings")
	}
	for _, forward := range []string{"127.0.0.1:8688", ""} {
		cmd, err := command(context.Background(), dir, ix, forward, "fixed")
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(cmd.Args[1:5], []string{"-F", jumpConfigName, "-J", front}) || cmd.Dir != dir || !slices.Contains(cmd.Args, "-oStrictHostKeyChecking=yes") {
			t.Fatal(cmd.Dir, cmd.Args)
		}
		if forward != "" && !slices.Contains(cmd.Args, "-W") {
			t.Fatal("missing tunnel")
		}
	}
	if !strings.Contains(jumpConfig, "StrictHostKeyChecking yes") || !strings.Contains(jumpConfig, "ForwardAgent no") || strings.Contains(jumpConfig, front) {
		t.Fatal("jump settings")
	}
	if err := UpdateInventory(dir, []string{front}, true); err != nil {
		t.Fatal(err)
	}
	if err := Allowed(dir, ix); err == nil {
		t.Fatal("direct fallback after inventory removal")
	}
	if err := Allowed(dir, "ix-b"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, jumpConfigName), []byte("Host *\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Allowed(dir, "ix-b"); err == nil {
		t.Fatal("modified config accepted")
	}
	if err := SetJump(dir, ix, "", plan().Revision); err != nil {
		t.Fatal(err)
	}
	if via, err := Route(dir, ix); err != nil || via != "" {
		t.Fatal(via, err)
	}
	if err := os.Chmod(filepath.Join(dir, jumpFile), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Allowed(dir, ix); err == nil {
		t.Fatal("unsafe routing file permissions")
	}
}
