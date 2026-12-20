package api

import (
	"bytes"
	"os"
	"path/filepath"
	"realmctl/internal/model"
	"realmctl/internal/peers"
	"strings"
	"testing"
)

func TestOperatorScopesKeysAndRemoteAudit(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	c.start()
	ab := a.pair(b.issue("manage"), "branch")
	ac := a.pair(c.issue("manage"), "other")
	id := strings.TrimPrefix(ab, "/api/peers/servers/")
	owner := a.token
	var issued struct {
		User model.Operator
		Key  string
	}
	edit := func(role string) map[string]any {
		return map[string]any{"name": "小周", "role": role, "servers": []string{id}}
	}
	a.getResult(a.send("POST", "/api/users", edit("read"), "", 200), &issued)
	if issued.User.Hash != "" || !strings.HasPrefix(issued.Key, "rctl_") {
		t.Fatal("invalid operator response")
	}
	stored, err := os.ReadFile(filepath.Join(a.api.Engine.DataDir, "state.json"))
	if err != nil || bytes.Contains(stored, []byte(issued.Key)) {
		t.Fatal("credential stored in plaintext")
	}
	a.token = issued.Key
	a.send("GET", "/api/overview", nil, "", 403)
	a.send("GET", "/api/users", nil, "", 403)
	a.send("GET", "/api/ssh", nil, "", 403)
	a.send("GET", "/api/services/api", nil, "", 403)
	a.send("POST", "/api/services/api/cancel", map[string]any{"confirm": true}, "", 403)
	a.send("GET", ac+"/rules", nil, "", 403)
	a.send("GET", ab+"/overview", nil, "", 200)
	a.send("POST", ab+"/targets", ports(), "", 403)
	var visible peers.Directory
	a.getResult(a.send("GET", "/api/peers", nil, "", 200), &visible)
	if len(visible.Servers) != 1 || visible.Servers[0].ID != id || visible.Servers[0].Role != "read" || len(visible.Addresses) != 0 {
		t.Fatal(visible)
	}
	a.token = owner
	path := "/api/users/" + issued.User.ID
	a.send("PUT", path, edit("manage"), "", 200)
	a.token = issued.Key
	a.send("POST", ab+"/targets", ports(), "", 200)
	a.send("PUT", ab+"/settings", map[string]any{"panel_https": true}, "", 403)
	a.send("POST", "/api/peers/invites", map[string]any{"role": "manage"}, "", 403)
	st := b.api.Engine.Store.Snapshot()
	if !strings.Contains(st.History[0].By, "小周") {
		t.Fatalf("missing operator attribution: %v", st.History)
	}
	a.token = owner
	a.send("PUT", path, edit("operate"), "", 200)
	a.token = issued.Key
	a.send("PATCH", ab+"/rules/"+st.Rules[0].ID, map[string]bool{"enabled": false}, "", 200)
	a.send("POST", ab+"/targets", ports(), "", 403)
	a.send("POST", ab+"/changes", map[string]string{"action": "delete"}, "", 403)
	a.token = owner
	var rotated struct{ Key string }
	a.getResult(a.send("POST", path+"/rotate", nil, "", 200), &rotated)
	a.token = issued.Key
	a.send("GET", "/api/session", nil, "", 401)
	a.token = rotated.Key
	a.send("GET", "/api/session", nil, "", 200)
	a.token = owner
	a.send("DELETE", path, nil, "", 200)
	a.token = rotated.Key
	a.send("GET", ab+"/overview", nil, "", 401)
}

func TestOnlyLocalOwnerCanSetProcessOrControlCredential(t *testing.T) {
	n := newNode(t)
	original := n.api.Engine.Store.Snapshot().Settings
	var issued struct{ Key string }
	n.getResult(n.send("POST", "/api/users", map[string]any{"name": "operator", "role": "admin"}, "", 200), &issued)
	n.token = issued.Key
	n.send("PUT", "/api/settings", map[string]string{"realm_bin": "/mock/realm"}, "", 403)
	n.send("PUT", "/api/settings", map[string]string{"reload_mode": "ports"}, "", 403)
	n.send("PUT", "/api/settings", map[string]string{"token": "not-a-real-secret"}, "", 403)
	n.send("PUT", "/api/settings", map[string]string{"log_level": "error"}, "", 200)
	after := n.api.Engine.Store.Snapshot().Settings
	if after.RealmBin != original.RealmBin || after.Token != original.Token || after.LogLevel != "error" {
		t.Fatal("wrong authority over local configuration")
	}
}
