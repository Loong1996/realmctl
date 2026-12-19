package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
)

type apiClient struct {
	n       *node
	key, id string
}

func (c apiClient) request(method, path string, body any, tag, key string, want int, preview ...string) *httptest.ResponseRecorder {
	c.n.t.Helper()
	var raw []byte
	if data, ok := body.([]byte); ok {
		raw = data
	} else if body != nil {
		raw, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if tag != "" {
		req.Header.Set("If-Match", tag)
	}
	if len(preview) > 0 {
		req.Header.Set("X-Preview-ID", preview[0])
	}
	res := httptest.NewRecorder()
	c.n.handler.ServeHTTP(res, req)
	if res.Code != want {
		c.n.t.Fatalf("%s %s expected %d, got %d, %s", method, path, want, res.Code, res.Body)
	}
	if strings.HasPrefix(path, v1Root+"/") {
		if res.Header().Get("Cache-Control") != "no-store" || len(res.Header().Get("X-Request-ID")) != 24 {
			c.n.t.Fatal("unsafe headers")
		}
		if want >= 400 && res.Header().Get("Content-Type") != "application/problem+json" {
			c.n.t.Fatal("missing problem details")
		}
	}
	return res
}
func (c apiClient) get(path string, want int) *httptest.ResponseRecorder {
	return c.request("GET", path, nil, "", "", want)
}
func owner(n *node) apiClient { return apiClient{n: n, key: n.token} }
func createClient(n *node, input integration.Registration) apiClient {
	n.t.Helper()
	row := owner(n).request("POST", "/api/apps", input, "", "", 200)
	var created struct{ ID, Key string }
	n.getResult(row.Body.Bytes(), &created)
	if !integration.ObjectID.MatchString(created.ID) || created.Key == "" {
		n.t.Fatal("no app key")
	}
	return apiClient{n: n, id: created.ID, key: created.Key}
}
func newClient(n *node, grants ...integration.Grant) apiClient {
	return createClient(n, integration.Registration{Name: "值班机器人", Expires: time.Now().UTC().Add(time.Hour), Grants: grants})
}
func fullGrant(server string) integration.Grant {
	return integration.Grant{Server: server, Scopes: integration.AllScopes}
}
func TestAppCRUD(t *testing.T) {
	n := newNode(t)
	c := newClient(n, fullGrant("local"))
	base := v1Root + "/servers/local"
	list := base + "/rules"
	c.get("/api/session", 401)
	owner(n).get(v1Root+"/servers", 401)
	c.get(v1Root+"/settings", 404)
	c.get(v1Root+"/users", 404)
	c.get(v1Root+"/ssh/jobs", 404)
	c.get(v1Root+"/servers?token=test", 400)
	for _, path := range []string{"/capabilities", "/servers", "/alerts", "/servers/local/metrics"} {
		c.get(v1Root+path, 200)
	}
	tag := c.get(list, 200).Header().Get("ETag")
	create := sampleEdit(18567)
	c.request("POST", list, create, "", "", 428)
	c.request("POST", list, create, tag, "", 400)
	res := c.request("POST", list, create, tag, integration.Random(12), 200)
	var added integration.Receipt
	n.getResult(res.Body.Bytes(), &added)
	if added.Status != "applied" || added.RuleID == "" || added.Changed != 1 {
		t.Fatal(added)
	}
	item := list + "/" + added.RuleID
	tag = c.get(item, 200).Header().Get("ETag")
	for _, bad := range []string{`{"enabled":null}`, `{"enabled":false,"enabled":true}`, `{"Enabled":true}`, `{"enabled":true,"other":1}`, `{"enabled":true}{}`} {
		c.request("PATCH", item, []byte(bad), tag, integration.Random(12), 400)
	}
	create.RemoteHost = "192.0.2.8"
	c.request("PUT", item, create, tag, integration.Random(12), 200)
	c.request("DELETE", item, nil, tag, integration.Random(12), 412)
	tag = c.get(item, 200).Header().Get("ETag")
	key := integration.Random(12)
	res = c.request("DELETE", item, nil, tag, key, 200)
	c.get(item, 404)
	n.api.apps = integration.Open(n.api.Engine.DataDir)
	same := c.request("DELETE", item, nil, tag, key, 200)
	if !bytes.Equal(same.Body.Bytes(), res.Body.Bytes()) {
		t.Fatal("changed receipt after restart")
	}
	c.get(same.Header().Get("Location"), 200)
	c.request("PUT", item, create, tag, key, 409)
	c.request("DELETE", item, nil, tag, integration.Random(12), 412)
	tag = c.get(list, 200).Header().Get("ETag")
	edits := ops.RuleEdits{Changes: []ops.RuleEdit{{Action: "create", Rule: sampleEdit(18443)}, {Action: "create", Rule: sampleEdit(18445)}}}
	c.request("POST", base+"/changes", edits, tag, key, 400)
	preview := c.request("POST", base+"/changes/preview", edits, tag, "", 200)
	var view struct {
		ID string `json:"preview_id"`
	}
	n.getResult(preview.Body.Bytes(), &view)
	if !configTag.MatchString(view.ID) || len(n.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("invalid preview")
	}
	edits.Changes[0].Rule.Name = "modified"
	c.request("POST", base+"/changes", edits, tag, integration.Random(12), 400, view.ID)
	edits.Changes[0].Rule.Name = "网站"
	c.request("POST", base+"/changes", edits, tag, integration.Random(12), 200, view.ID)
	if len(n.api.Engine.Store.Snapshot().Rules) != 2 {
		t.Fatal("commit failed")
	}
	owner(n).request("POST", "/api/apps/"+c.id+"/rotate", nil, "", "", 200)
	c.get(list, 401)
	for _, name := range []string{"state.json", "integrations.json", "app-audit.jsonl"} {
		raw, err := os.ReadFile(filepath.Join(n.api.Engine.DataDir, name))
		if err != nil || bytes.Contains(raw, []byte(c.key)) {
			t.Fatalf("check %s failed", name)
		}
	}
	owner(n).request("DELETE", "/api/apps/"+c.id, nil, "", "", 200)
	if len(n.api.apps.Read().Apps) > 0 {
		t.Fatal("still granted")
	}
}
func TestAppRestrictedPeer(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	peer := a.pair(b.issue("manage"), "B")
	id := strings.TrimPrefix(peer, "/api/peers/servers/")
	other := c.pair(b.issue("manage"), "B")
	b.send("POST", "/api/targets", ports(), "", 200)
	st := b.api.Engine.Store.Snapshot()
	rid, hidden := st.Rules[0].ID, st.Rules[1].ID
	grant := integration.Grant{Server: id, Scopes: []string{"servers:read", "rules:read", "rules:toggle"}, Rules: []string{rid}, Write: []string{rid}}
	client := newClient(a, grant)
	base := v1Root + "/servers/" + id + "/rules"
	client.get(v1Root+"/servers/local/rules", 404)
	client.get(v1Root+"/servers/"+id+"/metrics", 403)
	client.get(v1Root+"/alerts", 403)
	client.get(v1Root+"/stream", 403)
	client.get(base+"/"+hidden, 404)
	for _, bad := range []string{"10.0.1.10", "source_ids", "remote_host", hidden, "listen_addr", "revision_secret", "target"} {
		if strings.Contains(client.get(base, 200).Body.String(), bad) {
			t.Fatal("leaked " + bad)
		}
	}
	item := base + "/" + rid
	tag := client.get(item, 200).Header().Get("ETag")
	c.send("PATCH", other+"/rules/"+hidden, map[string]bool{"enabled": false}, "", 200)
	disabled := map[string]bool{"enabled": false}
	client.request("PATCH", item, disabled, tag, integration.Random(12), 412)
	tag = client.get(item, 200).Header().Get("ETag")
	client.request("DELETE", item, nil, tag, integration.Random(12), 403)
	res := client.request("PATCH", item, disabled, tag, integration.Random(12), 200)
	client.get(res.Header().Get("Location"), 200)
	for _, r := range b.api.Engine.Store.Snapshot().Rules {
		if r.Enabled {
			t.Fatal("lost concurrent update")
		}
	}
	a.send("POST", peer+"/apply-rules", nil, "", 404)
	if err := b.api.Engine.Store.Update(func(st *model.State) error { st.Rules[0].RemoteHost = "192.0.2.11"; return nil }); err != nil {
		t.Fatal(err)
	}
	client.get(item, 404)
	client.request(http.MethodPatch, item, disabled, tag, integration.Random(12), 403)
}

func TestAppConcurrentSubmissions(t *testing.T) {
	n := newNode(t)
	client := newClient(n, fullGrant("local"))
	list := v1Root + "/servers/local/rules"
	etag := client.get(list, 200).Header().Get("ETag")
	key := integration.Random(16)
	data, _ := json.Marshal(sampleEdit(16782))
	const count = 10
	gate := make(chan struct{})
	replies := make(chan *httptest.ResponseRecorder, count)
	for i := 0; i < count; i++ {
		go func() {
			req := httptest.NewRequest("POST", list, bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+client.key)
			req.Header.Set("If-Match", etag)
			req.Header.Set("Idempotency-Key", key)
			<-gate
			rec := httptest.NewRecorder()
			n.handler.ServeHTTP(rec, req)
			replies <- rec
		}()
	}
	close(gate)
	operation := ""
	for i := 0; i < count; i++ {
		res := <-replies
		if res.Code != 200 && res.Code != 202 {
			t.Fatalf("concurrent response %d %s", res.Code, res.Body)
		}
		var row integration.Receipt
		n.getResult(res.Body.Bytes(), &row)
		if operation == "" {
			operation = row.ID
		}
		if operation != row.ID {
			t.Fatal("more than one operation issued")
		}
	}
	st := n.api.Engine.Store.Snapshot()
	if len(st.Rules) != 1 || len(st.APIReceipts) != 1 || n.syncs.Load() != 1 {
		t.Fatal("duplicate write")
	}
	if !strings.Contains(client.get(v1Root+"/operations/"+operation, 200).Body.String(), "applied") {
		t.Fatal("missing final result")
	}
}
func TestAppReconcileAfterLostResponse(t *testing.T) {
	a, b := newNode(t), newNode(t)
	b.start()
	id := strings.TrimPrefix(a.pair(b.issue("manage"), "B"), "/api/peers/servers/")
	c := newClient(a, fullGrant(id))
	list := v1Root + "/servers/" + id + "/rules"
	tag := c.get(list, 200).Header().Get("ETag")
	key := integration.Random(16)
	written := c.request("POST", list, sampleEdit(19222), tag, key, 200)
	var row integration.Receipt
	a.getResult(written.Body.Bytes(), &row)
	// Simulate losing B's acknowledgement before persisting the response.
	if err := a.api.apps.Update(func(st *integration.State) error {
		op := st.Operations[row.ID]
		op.Status = "pending"
		op.Response = 202
		op.RuleID = ""
		op.RuleIDs = nil
		op.Revision = ""
		st.Operations[row.ID] = op
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	a.api.apps = integration.Open(a.api.Engine.DataDir)
	prior := b.syncs.Load()
	c.request("POST", list, sampleEdit(19222), tag, key, 502)
	res := c.get(written.Header().Get("Location"), 200)
	if !bytes.Equal(written.Body.Bytes(), res.Body.Bytes()) {
		t.Fatalf("did not recover target receipt: %s", res.Body)
	}
	c.request("POST", list, sampleEdit(19222), tag, key, 200)
	if b.syncs.Load() != prior || len(b.api.Engine.Store.Snapshot().Rules) != 1 {
		t.Fatal("unknown write replayed")
	}
	other := newClient(a, fullGrant(id))
	other.get(written.Header().Get("Location"), 404)
}

func TestOldPeerNeverReceivesUnsafeFallback(t *testing.T) {
	a, b := newNode(t), newNode(t)
	b.api.Peers.Close()
	var writes atomic.Int32
	b.api.Peers = peers.New(b.api.Engine.Store, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			writes.Add(1)
			http.Error(w, "no", http.StatusBadRequest)
			return
		}
		writeJSON(w, 200, map[string]any{"role": "manage", "revision": strings.Repeat("a", 64),
			"rules": []model.Rule{{ID: "existing", ListenPort: 18080, TCP: true, Enabled: true}}})
	}))
	b.start()
	id := strings.TrimPrefix(a.pair(b.issue("manage"), "old"), "/api/peers/servers/")
	c := newClient(a, fullGrant(id))
	path := v1Root + "/servers/" + id + "/rules/existing"
	read := c.get(path, 200)
	if !strings.Contains(read.Body.String(), `"can_toggle":false`) {
		t.Fatal("legacy peer appears writable")
	}
	failed := c.request("PATCH", path, map[string]bool{"enabled": false}, read.Header().Get("ETag"), integration.Random(12), 409)
	if writes.Load() != 0 || !strings.Contains(failed.Body.String(), "upgrade_required") {
		t.Fatal("unsafe fallback")
	}
}

func TestApplicationAndOAuthSecretsStayPrivate(t *testing.T) {
	n := newNode(t)
	base := ops.ConfigRevision(n.api.Engine.Store.Snapshot())
	app := oauthClient(n, "owner")
	code, verifier := app.authorize(owner(n), true)
	tokens := app.form("/oauth/token", exchangeForm(code, verifier), 200)
	client := newClient(n, fullGrant("local"))
	hook := owner(n).request("PUT", "/api/apps/"+client.id+"/webhook", map[string]any{"url": "https://events.example.org/callback", "events": []string{"server.offline"}}, "", "", 200)
	shared := formValue(hook, "webhook_secret")
	if shared == "" {
		t.Fatal("missing hook key")
	}
	access, refresh := formValue(tokens, "access_token"), formValue(tokens, "refresh_token")
	private, err := os.ReadFile(filepath.Join(n.api.Engine.DataDir, "integrations.json"))
	if err != nil {
		t.Fatal(err)
	}
	hidden := []string{access, refresh, code, verifier, app.key, client.key}
	for _, value := range hidden {
		if len(value) < 16 || bytes.Contains(private, []byte(value)) {
			t.Fatal("non-recoverable app credential stored in plaintext")
		}
	}
	hidden = append(hidden, shared)
	for _, path := range []string{"/api/apps", "/api/apps/audit", "/api/authorizations", "/api/overview", "/api/fleet", "/api/history", "/api/config", "/api/peers", "/api/events"} {
		body := owner(n).get(path, 200).Body.String()
		for _, value := range hidden {
			if strings.Contains(body, value) || strings.Contains(body, integration.Digest(value)) {
				t.Fatalf("credential exposed in %s", path)
			}
		}
	}
	if ops.ConfigRevision(n.api.Engine.Store.Snapshot()) != base {
		t.Fatal("authentication changed the forwarding validator")
	}
}

func TestInvalidCredentialResponsesDoNotBlockValidClients(t *testing.T) {
	n := newNode(t)
	c := newClient(n, fullGrant("local"))
	for i := 0; i < 60; i++ {
		owner(n).get(v1Root+"/servers", 401)
	}
	res := owner(n).get(v1Root+"/servers", 429)
	if res.Header().Get("Retry-After") != "60" {
		t.Fatal("missing retry interval")
	}
	c.get(v1Root+"/servers", 200)
}
