package sshlink

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnlyLocalInventoryAndLoopback(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"-oProxyCommand=test", "user@@example.com", "bob@-option", "bob;id@host", "test host", "root@host:0", "alias:70000", "root@host:22\nother", "root@[bad]", "*.example.org", "host:22 -p 1", "root@[::]:1000"} {
		if err := UpdateInventory(dir, []string{bad}, false); err == nil {
			t.Errorf("invalid host %q was authorized", bad)
		}
	}
	if err := Allowed(dir, "server01"); err == nil {
		t.Fatal("empty inventory allowed")
	}
	hosts := []string{"ops@server.local:2222", "server01", "root@[2001:db8::1]:22"}
	if err := UpdateInventory(dir, hosts, false); err != nil {
		t.Fatal(err)
	}
	for _, target := range hosts {
		cmd, err := command(context.Background(), dir, target, "127.0.0.1:8688", "")
		if err != nil {
			t.Fatal(err)
		}
		args := strings.Join(cmd.Args, " ")
		if !strings.Contains(args, "-W 127.0.0.1:8688") || !strings.Contains(args, "StrictHostKeyChecking=yes") || !strings.Contains(args, "BatchMode=yes") {
			t.Fatal(args)
		}
	}
	for _, addr := range []string{"0.0.0.0:8688", "192.0.2.1:443", "localhost:8888", "127.0.0.1:8687", "127.0.0.1:22"} {
		if _, err := command(context.Background(), dir, hosts[0], addr, ""); err == nil {
			t.Error(addr)
		}
	}
	if err := UpdateInventory(dir, hosts[:1], true); err != nil {
		t.Fatal(err)
	}
	if err := Allowed(dir, hosts[0]); err == nil {
		t.Fatal("removed host still usable")
	}
	if err := os.Chmod(filepath.Join(dir, inventory), 0666); err != nil {
		t.Fatal(err)
	}
	if err := Allowed(dir, hosts[1]); err == nil {
		t.Fatal("accepted writable inventory")
	}
}

func TestCustomControlPortReachesLoopbackOnly(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ target, expected string }{
		{"ops@node.example:2222", "-l ops -p 2222 -W 127.0.0.1:8688 node.example"},
		{"root@[2001:db8::17]:6022", "-l root -p 6022 -W 127.0.0.1:8688 2001:db8::17"},
		{"office", "-W 127.0.0.1:8688 office"},
	} {
		if err := UpdateInventory(dir, []string{tc.target}, false); err != nil {
			t.Fatal(err)
		}
		cmd, err := command(context.Background(), dir, tc.target, "127.0.0.1:8688", "")
		if err != nil || !strings.HasSuffix(strings.Join(cmd.Args, " "), tc.expected) {
			t.Fatal(tc, err)
		}
	}
}

func command(ctx context.Context, dir, target, forward, script string) (*exec.Cmd, error) {
	v, err := Routes(dir)
	if err != nil {
		return nil, err
	}
	return v.systemCommand(ctx, dir, target, forward, script, false)
}
