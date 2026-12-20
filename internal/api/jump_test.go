package api

import (
	"realmctl/internal/sshlink"
	"testing"
)

func TestLocalJumpOwnerAndPreconditions(t *testing.T) {
	n := newNode(t)
	dir := n.api.Engine.DataDir
	if err := sshlink.UpdateInventory(dir, []string{"front", "ix"}, false); err != nil {
		t.Fatal(err)
	}
	owner := owner(n)
	var v sshlink.InventoryView
	n.getResult(owner.get("/api/ssh", 200).Body.Bytes(), &v)
	if v.Revision == "" || len(v.Hosts) != 2 {
		t.Fatal(v)
	}
	entry := map[string]any{"target": "ix", "via": "front", "revision": v.Revision, "confirm": true}
	user := owner.request("POST", "/api/users", map[string]any{"name": "review", "role": "admin"}, "", "", 200)
	var account struct{ Key string }
	n.getResult(user.Body.Bytes(), &account)
	admin := apiClient{n: n, key: account.Key}
	admin.request("PUT", "/api/ssh/jump", entry, "", "", 403)
	client := newClient(n, fullGrant("local"))
	client.get("/api/ssh", 401)
	client.request("PUT", v1Root+"/ssh/jump", entry, "", "", 404)
	entry["flags"] = "-p 22"
	owner.request("PUT", "/api/ssh/jump", entry, "", "", 400)
	delete(entry, "flags")
	owner.request("PUT", "/api/ssh/jump", entry, "", "", 200)
	owner.request("PUT", "/api/ssh/jump", entry, "", "", 412)
	n.getResult(owner.get("/api/ssh", 200).Body.Bytes(), &v)
	if v.Jumps["ix"] != "front" {
		t.Fatal(v)
	}
	entry["revision"] = v.Revision
	entry["via"] = ""
	n.api.deployments.last = &SSHJob{}
	owner.request("PUT", "/api/ssh/jump", entry, "", "", 409)
	n.api.deployments.last = &SSHJob{Done: true, Preview: true, CanApply: true}
	n.api.deployments.approval = &updateApproval{}
	owner.request("PUT", "/api/ssh/jump", entry, "", "", 200)
	if n.api.deployments.last.CanApply || n.api.deployments.approval != nil {
		t.Fatal("route change did not invalidate preview")
	}
}
