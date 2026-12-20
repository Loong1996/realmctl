package sshlink

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"realmctl/internal/model"
	"realmctl/internal/upgrade"
)

func TestManagedScriptsParseAndBindReceipt(t *testing.T) {
	for _, script := range []string{checkBuild, launchBuild, readBuild, launchSite, siteArch, reviewSite + "review", reviewSite + "rollback", issueSiteInvite, peerSession, privileged(peerSession)} {
		if err := exec.Command("/bin/sh", "-nc", script).Run(); err != nil {
			t.Fatal(err)
		}
	}
	id := model.NewToken()
	raw, _ := json.Marshal(upgrade.Result{ID: id, State: "succeeded"})
	if _, err := decodeResult(raw, id); err != nil {
		t.Fatal(err)
	}
	if _, err := decodeResult(raw, model.NewToken()); err == nil {
		t.Fatal("accepted receipt for a different job")
	}
}

func TestParseManagedVersions(t *testing.T) {
	active := upgrade.Image{Version: "v0.2.0", Hash: upgrade.Digest([]byte("ctl"))}
	prior := upgrade.Image{Version: "v0.1.0", Hash: upgrade.Digest([]byte("prior"))}
	server := upgrade.Digest([]byte("abc"))
	prefix := fmt.Sprintf("arm64\n%s\n%s  realmctl\n%s  -\n/dev/mapper/root 1000000 400000 500000 40%% /", active.Version, active.Hash, server)
	data, _ := json.Marshal(upgrade.Backup{Old: prior, New: active})
	info, err := parseBuild([]byte(prefix + "\n\n" + string(data)))
	if err != nil || info.Server != server || !info.Backup.Matches(active) || info.Interrupted || info.Free != 500000*1024 {
		t.Fatal(info, err)
	}
	info, err = parseBuild([]byte(prefix + "\n" + string(data)))
	if err != nil || !info.Interrupted {
		t.Fatal(info, err)
	}
	for _, bad := range []string{"", prefix + "\ninvalid", strings.Replace(prefix, "arm64", "../../test", 1), strings.Replace(prefix, server, upgrade.Digest(nil), 1), strings.Replace(prefix, "500000", "NaN", 1)} {
		if _, err = parseBuild([]byte(bad)); err == nil {
			t.Fatal("invalid response accepted")
		}
	}
}
