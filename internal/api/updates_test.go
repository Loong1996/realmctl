package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/sshlink"
)

func TestUpdatesRequireOwnerAndVerifiedPreview(t *testing.T) {
	n, b := newNode(t), newNode(t)
	b.start()
	link := n.pair(b.issue("manage"), "branch")
	path := "/api/ssh/updates"
	n.send("POST", link+"/ssh/updates", map[string]any{}, "", 404)
	n.send("GET", link+"/ssh/updates", nil, "", 404)
	if err := sshlink.UpdateInventory(n.api.Engine.DataDir, []string{"lab"}, false); err != nil {
		t.Fatal(err)
	}
	for _, payload := range []map[string]any{
		{"hosts": []string{"lab"}, "action": "upgrade", "command": "ignored"},
		{"hosts": []string{"lab"}, "action": "upgrade", "version": "v1.2.3/raw"},
		{"hosts": []string{"lab"}, "action": "rollback", "version": "v1.2.3"},
		{"hosts": []string{"other"}, "action": "upgrade"},
		{"hosts": []string{"lab", "lab"}, "action": "upgrade"},
		{"hosts": []string{"lab"}, "action": "upgrade", "parallel": 4},
		{"hosts": []string{"lab"}, "action": "install"},
	} {
		n.send("POST", path, payload, "", 400)
	}
	id := model.NewToken()
	confirm := map[string]bool{"confirm": true}
	n.send("POST", path+"/"+id, confirm, "", 409)
	n.send("POST", path+"/"+id, map[string]bool{"confirm": false}, "", 400)
	n.send("POST", path+"/"+id+"/refresh", nil, "", 409)
	queue := &n.api.deployments
	n.send("POST", path, map[string]any{"hosts": []string{"lab"}, "action": "upgrade", "revision": "stale"}, "", 409)
	n.send("POST", "/api/ssh/jobs", map[string]any{"hosts": []string{"lab"}, "role": "read", "revision": "stale"}, "", 409)
	view, err := sshlink.Routes(n.api.Engine.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	queue.last = &SSHJob{inventory: view.Revision, ID: id, Preview: true, Action: "upgrade", Done: true, CanApply: true, Items: []SSHJobItem{{Host: "lab", Outcome: "ready"}}}
	queue.approval = &updateApproval{expires: time.Now().Add(-time.Minute)}
	n.send("POST", path+"/"+id, confirm, "", 409)
	queue.approval.expires = time.Now().Add(time.Minute)
	// CLI edits leave the original host allowed but invalidate the entire preview.
	if err := sshlink.UpdateInventory(n.api.Engine.DataDir, []string{"extra"}, false); err != nil {
		t.Fatal(err)
	}
	n.send("POST", path+"/"+id, confirm, "", 409)
	if queue.approval != nil || queue.last.CanApply {
		t.Fatal("stale SSH authorization survived")
	}
	view, _ = sshlink.Routes(n.api.Engine.DataDir)
	queue.last.inventory, queue.last.CanApply = view.Revision, true
	queue.approval = &updateApproval{expires: time.Now().Add(time.Minute)}
	if err := sshlink.UpdateInventory(n.api.Engine.DataDir, []string{"lab"}, true); err != nil {
		t.Fatal(err)
	}
	n.send("POST", path+"/"+id, confirm, "", 409)
	queue.last.Done = false
	n.send("POST", "/api/ssh/jobs", map[string]any{"hosts": []string{"lab"}, "role": "read"}, "", 400)
	if err := sshlink.UpdateInventory(n.api.Engine.DataDir, []string{"lab"}, false); err != nil {
		t.Fatal(err)
	}
	n.send("POST", path, map[string]any{"hosts": []string{"lab"}, "action": "upgrade"}, "", 409)
	n.send("POST", "/api/ssh/jobs", map[string]any{"hosts": []string{"lab"}, "role": "read"}, "", 409)
	var issued struct {
		Key string `json:"key"`
	}
	n.getResult(n.send("POST", "/api/users", map[string]any{"name": "有限管理员", "role": "admin"}, "", 200), &issued)
	n.token = issued.Key
	n.send("GET", path, nil, "", 403)
	n.send("GET", "/api/ssh/jobs/"+id, nil, "", 403)
	n.send("POST", path, confirm, "", 403)
	n.send("POST", path+"/"+id, confirm, "", 403)
	n.send("POST", path+"/"+id+"/refresh", nil, "", 403)
}

func TestDispatchedUpgradeIsNeverReplayed(t *testing.T) {
	dir := t.TempDir()
	q := deploymentQueue{latest: &SSHJob{ID: model.NewToken(), Action: "upgrade", Items: []SSHJobItem{{Outcome: "succeeded"}, {Outcome: "running", Task: model.NewToken()}, {Outcome: "queued"}}}}
	if !q.persist(dir) {
		t.Fatal("missing record")
	}
	info, err := os.Stat(filepath.Join(dir, updateRecord))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	var recovered deploymentQueue
	recovered.loadUpdate(dir)
	result := recovered.applied()
	if result == nil || !result.Done || result.CanApply || result.Items[0].Outcome != "succeeded" || result.Items[1].Outcome != "unknown" || result.Items[2].Outcome != "skipped" {
		t.Fatal(result)
	}
	raw, _ := json.Marshal(result)
	if strings.Contains(string(raw), "certificate") || strings.Contains(string(raw), "token") {
		t.Fatal("leaked credentials")
	}
	result.Items[1].Task = ""
	if recovered.applied().Items[1].Task == "" {
		t.Fatal("snapshot alias")
	}
}

func TestCanaryStopsNewWaves(t *testing.T) {
	var mu sync.Mutex
	var started []int
	list := []int{3, 4, 5, 6, 7, 8}
	skipped := waves(list, 3, func(i int) bool {
		mu.Lock()
		defer mu.Unlock()
		started = append(started, i)
		return i != 5
	})
	if !slices.Equal(skipped, []int{7, 8}) || started[0] != 3 || len(started) != 4 {
		t.Fatal(started, skipped)
	}
	skipped = waves(list, 3, func(i int) bool {
		if i != 3 {
			t.Error(i)
		}
		return false
	})
	if !slices.Equal(skipped, list[1:]) {
		t.Fatal(skipped)
	}
}

func TestAdoptionRequiresOwnerScopeAndExactConfirmation(t *testing.T) {
	n := newNode(t)
	path := "/api/ssh/updates"
	dir := n.api.Engine.DataDir
	if err := sshlink.UpdateInventory(dir, []string{"fixture"}, false); err != nil {
		t.Fatal(err)
	}
	hosts := []string{"fixture"}
	for _, body := range []map[string]any{
		{"action": "adopt", "hosts": hosts},
		{"action": "adopt", "hosts": hosts, "pair": "admin"},
		{"action": "adopt", "hosts": hosts, "version": "latest", "pair": "manage"},
		{"action": "adopt", "hosts": hosts, "directory": "/opt/other", "pair": "read"},
		{"action": "adopt", "hosts": hosts, "pair": "manage", "command": "ignored"},
		{"action": "upgrade", "hosts": hosts, "pair": "read"},
		{"action": "rollback", "hosts": hosts, "pair": "manage"},
	} {
		n.send("POST", path, body, "", 400)
	}
	view, e := sshlink.Routes(dir)
	if e != nil {
		t.Fatal(e)
	}
	queue := &n.api.deployments
	id := model.NewToken()
	queue.last = &SSHJob{inventory: view.Revision, Preview: true, ID: id, Action: "adopt", Pair: "manage", CanApply: true, Done: true, Items: []SSHJobItem{{Host: "fixture", Outcome: "ready"}}}
	queue.approval = &updateApproval{expires: time.Now().Add(time.Minute)}
	for _, body := range []map[string]any{
		{"confirm": true},
		{"confirm": true, "adopt": true, "pair": "read"},
		{"confirm": true, "adopt": true, "pair": "manage", "data_dir": "/other"},
		{"confirm": false, "adopt": true, "pair": "manage"},
	} {
		n.send("POST", path+"/"+id, body, "", 400)
		if queue.latest != nil || queue.approval == nil {
			t.Fatal("invalid confirm had side effects")
		}
	}
	confirm := map[string]any{"confirm": true, "adopt": true, "pair": "manage"}
	n.send("POST", path+"/"+id, confirm, "", 409)
	queue.last.Items[0].linkRevision = "changed"
	n.send("POST", path+"/"+id, confirm, "", 409)
	if queue.approval != nil || queue.last.CanApply {
		t.Fatal("outdated peer selection still actionable")
	}
	var u struct{ Key string }
	n.getResult(n.send("POST", "/api/users", map[string]any{"name": "limited", "role": "admin"}, "", 200), &u)
	n.token = u.Key
	n.send("POST", path, map[string]any{"action": "adopt", "hosts": hosts, "pair": "keep"}, "", 403)
	n.send("POST", path+"/"+id, confirm, "", 403)
	n.send("PUT", "/api/peers/listen", map[string]any{"listen": "127.0.0.1:8688", "ensure_ssh": true}, "", 403)
}

func TestTakeoverReceiptsAreReadOnlyAfterRestart(t *testing.T) {
	dir := t.TempDir()
	q := deploymentQueue{latest: &SSHJob{ID: model.NewToken(), Action: "adopt", Pair: "read", Items: []SSHJobItem{{Host: "lab", Directory: "/root/realmctl", DataDir: "/var/lib/old", Pair: "read", Outcome: "running"}}}}
	if !q.persist(dir) {
		t.Fatal("not persisted")
	}
	var next deploymentQueue
	next.loadUpdate(dir)
	old := next.applied()
	if old == nil || old.Action != "adopt" || old.CanApply || !old.Done || old.Items[0].Outcome != "unknown" || old.Items[0].DataDir != "/var/lib/old" {
		t.Fatal("unsafe recovery", old)
	}
}

func TestAdoptionPeerSelectionIgnoresUnrelatedLinks(t *testing.T) {
	target := model.LinkedServer{ID: "one", SSH: "old", Role: "read"}
	other := model.LinkedServer{ID: "two", SSH: "new"}
	approved := linkRevision([]model.LinkedServer{target}, "old", "one")
	if approved != linkRevision([]model.LinkedServer{other, target}, "old", "one") {
		t.Fatal("unrelated pairing invalidated batch")
	}
	for _, v := range []model.LinkedServer{{ID: "one", SSH: "old", Role: "manage"}, {ID: "one", SSH: "new"}, {ID: "two", SSH: "old"}} {
		if approved == linkRevision([]model.LinkedServer{v}, "old", "one") {
			t.Fatal("changed identity, route or grant unnoticed")
		}
	}
}
