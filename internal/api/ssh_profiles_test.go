package api

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"realmctl/internal/sshlink"
)

func TestSSHProfilesOwnerOnlyAndRedacted(t *testing.T) {
	n := newNode(t)
	o := owner(n)
	base := "/api/ssh"
	account := o.request("POST", "/api/users", map[string]any{"name": "ops", "role": "admin"}, "", "", 200)
	var creds struct{ Key string }
	n.getResult(account.Body.Bytes(), &creds)
	admin := apiClient{n: n, key: creds.Key}
	app := newClient(n, fullGrant("local"))
	plan := func() sshlink.InventoryView {
		var inventory sshlink.InventoryView
		n.getResult(o.get(base, 200).Body.Bytes(), &inventory)
		return inventory
	}
	before := plan()
	p := sshlink.Profile{Name: "my-host", Host: "192.0.2.13", Port: 2233, User: "test", Auth: "password", Fingerprint: "SHA256:" + base64.RawStdEncoding.EncodeToString(make([]byte, 32))}
	const secret = "redaction-test-password"
	input := map[string]any{"confirm": true, "revision": before.Revision, "profile": p, "credential": map[string]string{"password": secret}}
	for _, path := range []string{"/hosts", "/test", "/fingerprint"} {
		method := http.MethodPost
		if path == "/hosts" {
			method = http.MethodPut
		}
		admin.request(method, base+path, input, "", "", 403)
		app.request(method, base+path, input, "", "", 401)
		app.get(v1Root+"/ssh"+path, 404)
	}
	input["command"] = "invalid"
	o.request("PUT", base+"/hosts", input, "", "", 400)
	delete(input, "command")
	resp := o.request("PUT", base+"/hosts", input, "", "", 200)
	for _, s := range []string{resp.Body.String(), o.get(base, 200).Body.String(), o.get("/api/config", 200).Body.String(), o.get("/api/apps/audit", 200).Body.String()} {
		if strings.Contains(s, secret) || strings.Contains(s, "master.key") || strings.Contains(s, `"encrypted"`) {
			t.Fatal("disclosed SSH credential")
		}
	}
	view := plan()
	if len(view.Hosts) != 1 || view.Profiles[p.Name].Host != p.Host {
		t.Fatal("missing projected profile")
	}
	o.request("PUT", base+"/hosts", input, "", "", 412)
	input["revision"] = view.Revision
	input["replace"] = true
	delete(input, "credential")
	p.Host = "192.0.2.14"
	input["profile"] = p
	o.request("PUT", base+"/hosts", input, "", "", 400)
	rem := map[string]any{"target": p.Name, "confirm": true, "revision": view.Revision}
	n.api.deployments.last = &SSHJob{}
	o.request("DELETE", base+"/hosts", rem, "", "", 409)
	n.api.deployments.last = &SSHJob{Done: true, Preview: true, CanApply: true}
	o.request("DELETE", base+"/hosts", rem, "", "", 200)
	if len(plan().Hosts) > 0 || n.api.deployments.last.CanApply {
		t.Fatal("stale SSH approval")
	}
	raw, _ := json.Marshal(n.api.Engine.Store.Snapshot())
	if strings.Contains(string(raw), secret) {
		t.Fatal("credentials saved in state")
	}
}

func TestOnlyOwnerCanManageServices(t *testing.T) {
	n := newNode(t)
	o := owner(n)
	root := "/api/services"
	var account struct{ Key string }
	n.getResult(o.request("POST", "/api/users", map[string]any{"name": "limited admin", "role": "admin"}, "", "", 200).Body.Bytes(), &account)
	admin := apiClient{n: n, key: account.Key}
	app := newClient(n, fullGrant("local"))
	admin.get(root, 403)
	app.get(root, 401)
	o.get(root, 200)
	for _, action := range []string{"/panel/install", "/panel/stop", "/panel/uninstall", "/api", "/web"} {
		method := "POST"
		if action == "/api" || action == "/web" {
			method = "PUT"
		}
		admin.request(method, root+action, map[string]any{"confirm": true}, "", "", 403)
		app.request(method, root+action, map[string]any{"confirm": true}, "", "", 401)
		o.request(method, root+action, map[string]any{"confirm": true, "revision": "stale", "exec": "ignored"}, "", "", 400)
	}
	o.request("POST", root+"/panel/restart", map[string]any{"confirm": true, "revision": "stale"}, "", "", 412)
}
