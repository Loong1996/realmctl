package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPanelUnitCommandsAndProtection(t *testing.T) {
	dir := t.TempDir()
	cmds := []string{}
	name := filepath.Join(dir, panelService)
	ctx := context.Background()
	run := func(_ context.Context, args ...string) (string, error) {
		if args[0] == "show" {
			if _, e := os.Stat(name); args[1] == panelService && e != nil {
				return "LoadState=not-found\nActiveState=inactive", nil
			}
			return "LoadState=loaded\nActiveState=active\nFragmentPath=" + filepath.Join(dir, args[1]) + "\nUnitFileState=enabled", nil
		}
		cmds = append(cmds, strings.Join(args, " "))
		return "", nil
	}
	action := func(verb string) error {
		return panelAction(ctx, dir, verb, "/opt/ctl home/realmctl", "/var/lib/ctl data", run)
	}
	if err := action("install"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(cmds, ",") != "daemon-reload,enable realmctl-panel.service,start realmctl-panel.service" {
		t.Fatal(cmds)
	}
	cmds = nil
	if err := action("ensure"); err != nil || len(cmds) != 0 {
		t.Fatal("unnecessary restart", err, cmds)
	}
	data, e := os.ReadFile(name)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []string{`ExecStart="/opt/ctl home/realmctl" panel run --data "/var/lib/ctl data"`, "Type=notify", "NotifyAccess=main", "TimeoutStartSec=20s", "RuntimeDirectoryMode=0700", "UMask=0077", "PartOf=realmctl.service", "Restart=on-failure"} {
		if !strings.Contains(string(data), v) {
			t.Fatal(string(data))
		}
	}
	for _, verb := range []string{"start", "stop", "restart", "enable", "disable"} {
		if e := action(verb); e != nil {
			t.Fatal(verb, e)
		}
	}
	if action("exec") == nil {
		t.Fatal("unrestricted systemctl command")
	}
	if e := action("uninstall"); e != nil {
		t.Fatal(e)
	}
	if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if e := os.WriteFile(name, []byte("custom unit"), 0644); e != nil {
		t.Fatal(e)
	}
	if action("install") == nil || action("uninstall") == nil || action("start") == nil {
		t.Fatal("operated on an unrelated unit")
	}
	for _, path := range []string{"relative", "/opt/$f", "/opt/%i", "/a\nExecStart=bad", "/tmp/../etc"} {
		if _, e := panelUnit(path, "/opt/data"); e == nil {
			t.Fatal(path)
		}
	}
}
