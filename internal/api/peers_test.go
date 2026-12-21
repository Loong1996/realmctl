package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"realmctl/internal/engine"
	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
	"realmctl/internal/store"
)

type node struct {
	t       *testing.T
	api     *Server
	token   string
	handler http.Handler
	syncs   atomic.Int32
}

func newNode(t *testing.T) *node {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(s *model.State) error { s.Settings.Firewall = "nft"; return nil }); err != nil {
		t.Fatal(err)
	}
	eng := engine.New(dir, dir, st, nil, noopRun{})
	n := &node{t: t, token: st.Snapshot().Settings.Token}
	eng.Apply = func(_ context.Context, _ firewall.Plan, backend, _ string) firewall.Status {
		n.syncs.Add(1)
		return firewall.Status{Applied: true, Backend: backend}
	}
	n.api = New(eng)
	n.handler = n.api.Handler()
	t.Cleanup(func() { n.api.Peers.Close() })
	return n
}

func (n *node) start() string {
	n.t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		n.t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	n.send("PUT", "/api/peers/listen", map[string]string{"listen": addr}, "", 200)
	return addr
}

func (n *node) issue(role string) string {
	n.t.Helper()
	var inv peers.Invitation
	n.getResult(n.send("POST", "/api/peers/invites", map[string]string{"role": role}, "", 200), &inv)
	return inv.Code
}
func (n *node) pair(code, name string) string {
	n.t.Helper()
	var server peers.ServerView
	n.getResult(n.send("POST", "/api/peers/servers", map[string]string{"name": name, "code": code}, "", 200), &server)
	if server.ID == "" {
		n.t.Fatal("missing ID")
	}
	return "/api/peers/servers/" + server.ID
}

func (n *node) getResult(raw []byte, out any) {
	n.t.Helper()
	if err := json.Unmarshal(raw, out); err != nil {
		n.t.Fatal(err)
	}
}

func (n *node) send(method, path string, body any, rev string, want int) []byte {
	n.t.Helper()
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			n.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+n.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if rev != "" {
		req.Header.Set("If-Match", `"`+rev+`"`)
	}
	res := httptest.NewRecorder()
	n.handler.ServeHTTP(res, req)
	if res.Code != want {
		n.t.Fatalf("%s %s: got %d want %d: %s", method, path, res.Code, want, res.Body)
	}
	return res.Body.Bytes()
}

func (n *node) revision(prefix string) string {
	n.t.Helper()
	var data struct{ Targets []ops.TargetInfo }
	n.getResult(n.send("GET", prefix+"/rules", nil, "", 200), &data)
	if len(data.Targets) != 1 {
		n.t.Fatalf("targets: %+v", data)
	}
	return data.Targets[0].Revision
}

func ports() map[string]any {
	return map[string]any{"name": "NAS", "host": "10.0.1.10", "ports": []any{
		map[string]any{"name": "网站", "listen_addr": "0.0.0.0", "listen_port": 1443, "remote_port": 443, "tcp": true, "udp": false},
		map[string]any{"name": "文件", "listen_addr": "::", "listen_port": 22000, "remote_port": 22000, "tcp": true, "udp": true},
	}}
}

func TestManyToManyControl(t *testing.T) {
	a, b, c, d := newNode(t), newNode(t), newNode(t), newNode(t)
	if b.api.Peers.Directory().Running {
		t.Fatal("peer listener must be opt-in")
	}
	b.start()
	d.start()
	code := b.issue("manage")
	ab := a.pair(code, "B")
	c.send("POST", "/api/peers/servers", map[string]string{"code": code}, "", 400)
	cb := c.pair(b.issue("read"), "B")
	ad := a.pair(d.issue("manage"), "D")
	cd := c.pair(d.issue("manage"), "D")
	if ab != cb || ad != cd || ab == ad || len(b.api.Peers.Directory().Controllers) != 2 || len(a.api.Peers.Directory().Servers) != 2 {
		t.Fatal("incorrect relationship graph")
	}
	dir := a.send("GET", "/api/peers", nil, "", 200)
	for _, secret := range []string{"PRIVATE KEY", "certificate", code, a.token, b.token} {
		if bytes.Contains(dir, []byte(secret)) {
			t.Fatal("sensitive value in directory")
		}
	}
	bin := filepath.Join(b.api.Engine.DataDir, "peer-identity.pem")
	if info, err := os.Stat(bin); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("identity permissions", err)
	}
	a.send("POST", ab+"/targets", ports(), "", 200)
	if b.syncs.Load() != 1 {
		t.Fatalf("batch made %d applies", b.syncs.Load())
	}
	c.send("GET", cb+"/rules", nil, "", 200)
	c.send("POST", cb+"/targets", ports(), "", 403)
	a.send("GET", ab+"/peers", nil, "", 404)
	a.send("GET", ab+"/peers/servers/anything/rules", nil, "", 404)
	a.send("PUT", ab+"/settings", map[string]string{"realm_bin": "/tmp/other"}, "", 403)
	a.send("PUT", ab+"/settings", map[string]string{"reload_mode": "ports"}, "", 403)
	a.send("PUT", ab+"/settings", map[string]string{"token": "do-not-change"}, "", 403)
	c.send("POST", cd+"/targets", ports(), "", 200)
	if len(a.api.Engine.Store.Snapshot().Rules) != 0 || len(c.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("wrote to the controller")
	}
	before := a.revision(ab)
	cdir := b.api.Peers.Directory().Controllers
	b.send("PUT", "/api/peers/controllers/"+cdir[1].ID, map[string]string{"role": "manage"}, "", 200)
	c.send("PATCH", cb+"/targets/10.0.1.10", map[string]bool{"enabled": false}, before, 200)
	a.send("DELETE", ab+"/targets/10.0.1.10", nil, before, 412)
	if got := b.api.Engine.Store.Snapshot().Rules; len(got) != 2 || got[0].Enabled || got[1].Enabled {
		t.Fatal(got)
	}
	if got := d.api.Engine.Store.Snapshot().Rules; len(got) != 2 || !got[0].Enabled || !got[1].Enabled {
		t.Fatal("changed unrelated server")
	}
	b.send("DELETE", "/api/peers/controllers/"+cdir[0].ID, nil, "", 200)
	a.send("GET", ab+"/overview", nil, "", 403)
	c.send("GET", cb+"/overview", nil, "", 200)
	a.send("GET", ad+"/overview", nil, "", 200)
	c.send("DELETE", cb+"/targets/10.0.1.10", nil, c.revision(cb), 200)
	if len(b.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("delete did not apply")
	}
}

func TestRestartAndSeparateListeners(t *testing.T) {
	a, b := newNode(t), newNode(t)
	b.send("PUT", "/api/peers/listen", map[string]string{"listen": model.ControlListen}, "", 400)
	b.send("PUT", "/api/peers/listen", map[string]string{"listen": "127.0.0.1:8686"}, "", 400)
	b.start()
	code := b.issue("manage")
	b.send("DELETE", "/api/peers/invites", nil, "", 200)
	a.send("POST", "/api/peers/servers", map[string]string{"code": code}, "", 400)
	path := a.pair(b.issue("manage"), "B")
	a.send("GET", path+"/overview", nil, "", 200)
	for _, n := range []*node{a, b} {
		n.api.Peers.Close()
		st, err := store.Open(n.api.Engine.DataDir)
		if err != nil {
			t.Fatal(err)
		}
		n.api.Engine.Store = st
		n.api = New(n.api.Engine)
		n.handler = n.api.Handler()
		if err := n.api.Peers.Start(); err != nil {
			t.Fatal(err)
		}
	}
	a.send("GET", path+"/rules", nil, "", 200)
	b.send("PUT", "/api/peers/listen", map[string]string{"listen": ""}, "", 200)
	a.send("GET", path+"/rules", nil, "", 502)
	a.send("DELETE", path, nil, "", 200)
	a.send("GET", path+"/rules", nil, "", 404)
	if len(b.api.Peers.Directory().Controllers) != 1 {
		t.Fatal("forget changed the other side")
	}
}

func TestTwoWritersOneRevision(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	ab := a.pair(b.issue("manage"), "B")
	cb := c.pair(b.issue("manage"), "B")
	a.send("POST", ab+"/targets", ports(), "", 200)
	key := a.revision(ab)
	var wg sync.WaitGroup
	ch := make(chan int, 2)
	for _, v := range []struct {
		n    *node
		path string
	}{{a, ab}, {c, cb}} {
		wg.Add(1)
		go func(n *node, path string) {
			defer wg.Done()
			r := httptest.NewRequest("PATCH", path+"/targets/10.0.1.10", strings.NewReader(`{"enabled":false}`))
			r.Header.Set("Authorization", "Bearer "+n.token)
			r.Header.Set("If-Match", `"`+key+`"`)
			res := httptest.NewRecorder()
			n.handler.ServeHTTP(res, r)
			ch <- res.Code
		}(v.n, v.path)
	}
	wg.Wait()
	got := map[int]int{}
	got[<-ch]++
	got[<-ch]++
	if got[200] != 1 || got[412] != 1 {
		t.Fatal(got)
	}
}

func TestRemoteConcurrentRecords(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	ab := a.pair(b.issue("manage"), "B")
	cb := c.pair(b.issue("manage"), "B")
	a.send("POST", ab+"/targets", ports(), "", 200)
	var first struct {
		Rules     []model.Rule      `json:"rules"`
		Revisions map[string]string `json:"revisions"`
	}
	a.getResult(a.send("GET", ab+"/rules", nil, "", 200), &first)
	if len(first.Rules) != 2 {
		t.Fatal(first)
	}
	r1, r2 := first.Rules[0], first.Rules[1]
	r1.RemotePort = 444
	c.send("PUT", cb+"/rules/"+r1.ID, r1, first.Revisions[r1.ID], 200)
	a.send("PUT", ab+"/rules/"+r1.ID, first.Rules[0], first.Revisions[r1.ID], 412)
	a.send("DELETE", ab+"/rules/"+r1.ID, nil, first.Revisions[r1.ID], 412)
	a.send("DELETE", ab+"/rules/"+r1.ID, nil, "", 428)
	r2.Remark = "已更新"
	a.send("PUT", ab+"/rules/"+r2.ID, r2, first.Revisions[r2.ID], 200)
	got := b.api.Engine.Store.Snapshot()
	if got.Rules[0].RemotePort != 444 || got.Rules[1].Remark != "已更新" {
		t.Fatal(got.Rules)
	}
	prev := ops.ConfigRevision(got)
	c.send("POST", cb+"/allows", map[string]string{"kind": "ip", "value": "192.0.2.1"}, "", 200)
	var list struct {
		Allows    []model.Allow     `json:"allows"`
		Revisions map[string]string `json:"revisions"`
	}
	a.getResult(a.send("GET", ab+"/allows", nil, "", 200), &list)
	item := list.Allows[0]
	item.Remark = "外地办公"
	c.send("PUT", cb+"/allows/"+item.ID, item, list.Revisions[item.ID], 200)
	a.send("PUT", ab+"/allows/"+item.ID, list.Allows[0], list.Revisions[item.ID], 412)
	a.send("DELETE", ab+"/allows/"+item.ID, nil, list.Revisions[item.ID], 412)
	var settings struct {
		Revision string `json:"revision"`
	}
	a.getResult(a.send("GET", ab+"/settings", nil, "", 200), &settings)
	c.send("PUT", cb+"/settings", map[string]int{"dns_interval_sec": 120}, settings.Revision, 200)
	a.send("PUT", ab+"/settings", map[string]int{"dns_interval_sec": 60}, settings.Revision, 412)
	now := b.api.Engine.Store.Snapshot()
	if now.Settings.DNSIntervalSec != 120 || now.Allows[0].Remark != "外地办公" || prev == ops.ConfigRevision(now) {
		t.Fatal("conflicting write was not isolated")
	}
}

func TestConnectionEditRequiresSameServerIdentity(t *testing.T) {
	a, b, other := newNode(t), newNode(t), newNode(t)
	initial := b.start()
	otherAddress := other.start()
	path := a.pair(b.issue("manage"), "B")
	a.send("PUT", path, map[string]string{"name": "其他", "address": otherAddress}, "", 400)
	if s := a.api.Peers.Directory().Servers[0]; s.Address != initial || s.Name != "B" {
		t.Fatal("changed on failed verification")
	}
	moved := b.start()
	a.send("PUT", path, map[string]string{"name": "新地址", "address": moved}, "", 200)
	a.send("GET", path+"/overview", nil, "", 200)
	if s := a.api.Peers.Directory().Servers[0]; s.Address != moved || s.Name != "新地址" {
		t.Fatal("update not stored")
	}
}

func TestEntryHostIsScopedToTheManagedServer(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	ab := a.pair(b.issue("manage"), "B")
	cb := c.pair(b.issue("read"), "B")
	a.send("POST", ab+"/targets", ports(), "", 200)
	before := b.send("GET", "/api/preview", nil, "", 200)
	initial := b.api.Engine.Store.Snapshot()
	syncs := b.syncs.Load()
	var cfg struct {
		EntryHost string `json:"entry_host"`
		Revision  string `json:"revision"`
	}
	a.getResult(a.send("GET", ab+"/settings", nil, "", 200), &cfg)
	old := cfg.Revision
	edit := map[string]string{"entry_host": "Relay.Example.Org."}
	c.send("PUT", cb+"/settings", edit, old, 403)
	a.send("PUT", ab+"/settings", edit, "", 428)
	a.send("PUT", ab+"/settings", map[string]string{"entry_host": "relay.example.org:8080"}, old, 400)
	a.send("PUT", ab+"/settings", edit, old, 200)
	a.send("PUT", ab+"/settings", map[string]string{"entry_host": ""}, old, 412)
	for _, path := range []string{"settings", "overview", "rules"} {
		var view map[string]any
		c.getResult(c.send("GET", cb+"/"+path, nil, "", 200), &view)
		if view["entry_host"] != "relay.example.org" {
			t.Errorf("shared %s entry: %v", path, view["entry_host"])
		}
	}
	after := b.api.Engine.Store.Snapshot()
	if a.api.Engine.Store.Snapshot().Settings.EntryHost != "" || after.Settings.EntryHost != "relay.example.org" ||
		after.Targets["10.0.1.10"].EntryHost != "" || ops.ConfigRevision(after) == ops.ConfigRevision(initial) {
		t.Fatal("address not scoped to B")
	}
	if b.syncs.Load() != syncs || !bytes.Equal(before, b.send("GET", "/api/preview", nil, "", 200)) {
		t.Fatal("a display-only edit triggered a sync or changed forwarding")
	}
	b.getResult(b.send("GET", "/api/settings", nil, "", 200), &cfg)
	a.send("PUT", ab+"/settings", map[string]any{"entry_host": "", "dns_interval_sec": 95}, cfg.Revision, 200)
	if b.syncs.Load() <= syncs || b.api.Engine.Store.Snapshot().Settings.EntryHost != "" {
		t.Fatal("combined edit did not sync or clear")
	}
}

func TestOutboundOnlyManagedServer(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	a.start()
	var inv peers.Invitation
	a.getResult(a.send("POST", "/api/peers/receive", map[string]string{}, "", 200), &inv)
	// Neither invitation type authorizes the opposite direction.
	b.send("POST", "/api/peers/servers", map[string]string{"code": inv.Code}, "", 400)
	b.send("POST", "/api/peers/reverse", map[string]string{"code": a.issue("manage"), "role": "manage"}, "", 400)
	b.send("POST", "/api/peers/reverse", map[string]string{"code": inv.Code, "name": "branch", "role": "read"}, "", 200)
	c.send("POST", "/api/peers/reverse", map[string]string{"code": inv.Code, "name": "other", "role": "manage"}, "", 400)
	d := a.api.Peers.Directory()
	if len(d.Servers) != 1 || !d.Servers[0].Reverse || len(d.Controllers) != 0 || b.api.Peers.Directory().Running {
		t.Fatal("incorrect reverse pairing", d)
	}
	ab := "/api/peers/servers/" + d.Servers[0].ID
	a.send("GET", ab+"/overview", nil, "", 200)
	a.send("POST", ab+"/targets", ports(), "", 403)
	a.send("GET", ab+"/peers", nil, "", 404)
	cID := b.api.Peers.Directory().Controllers[0].ID
	b.send("PUT", "/api/peers/controllers/"+cID, map[string]string{"role": "manage"}, "", 200)
	a.send("POST", ab+"/targets", ports(), "", 200)
	a.send("PUT", ab+"/settings", map[string]string{"realm_bin": "/other"}, "", 403)
	b.api.Peers.Close()
	if err := b.api.Peers.Start(); err != nil {
		t.Fatal(err)
	}
	a.send("PATCH", ab+"/targets/10.0.1.10", map[string]bool{"enabled": false}, a.revision(ab), 200)
	if got := b.api.Engine.Store.Snapshot().Rules; len(got) != 2 || got[1].Enabled {
		t.Fatal(got)
	}
	b.send("DELETE", "/api/peers/controllers/"+cID, nil, "", 200)
	if st := b.api.Engine.Store.Snapshot(); len(st.Callbacks) != 0 || len(st.Controllers) != 0 {
		t.Fatal("revocation did not persist")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	if _, _, err := a.api.Peers.Read(ctx, a.api.Engine.Store.Snapshot().Servers[0], "/api/overview"); err == nil {
		t.Fatal("unexpected result after revocation")
	}
}

func TestLocalNameIsInstallationMetadata(t *testing.T) {
	a, b := newNode(t), newNode(t)
	const path = "/api/peers/name"
	const alias = "上海 · 管理机"
	state := a.api.Engine.Store.Snapshot()
	host, _ := os.Hostname()
	before := a.syncs.Load()
	for _, input := range []map[string]any{{}, {"name": nil}, {"name": "x\ny"}, {"name": strings.Repeat("机", 65)}, {"name": "bad", "address": "192.0.2.1"}} {
		a.send("PUT", path, input, "", 400)
	}
	var directory peers.Directory
	a.getResult(a.send("PUT", path, map[string]string{"name": " " + alias + " ", "previous": ""}, "", 200), &directory)
	if directory.LocalName != alias || directory.Hostname != host || before != a.syncs.Load() {
		t.Fatal("unexpected host or sync", directory)
	}
	a.send("PUT", path, map[string]string{"name": "丢失的修改", "previous": ""}, "", 412)
	reopened, err := store.Open(a.api.Engine.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	now := reopened.Snapshot()
	if now.LocalName != alias || ops.ConfigRevision(state) != ops.ConfigRevision(now) || ops.SettingsRevision(state) != ops.SettingsRevision(now) || len(state.History) != len(now.History) {
		t.Fatal("name was not persisted separately from forwarding configuration")
	}
	if strings.Contains(string(a.send("GET", "/api/config", nil, "", 200)), alias) {
		t.Fatal("local name leaked into portable backup")
	}
	var overview struct {
		Hostname  string
		LocalName string `json:"local_name"`
	}
	a.getResult(a.send("GET", "/api/overview", nil, "", 200), &overview)
	if overview.LocalName != alias || overview.Hostname != host {
		t.Fatal(overview)
	}
	var fleet frame
	a.getResult(a.send("GET", "/api/fleet", nil, "", 200), &fleet)
	if len(fleet.Servers) != 1 || fleet.Servers[0].ID != "local" || fleet.Servers[0].Name != alias || fleet.Servers[0].Hostname != host {
		t.Fatal("local fleet name or network identity incorrect")
	}
	app := newClient(a, fullGrant("local"))
	for _, p := range []string{"/servers", "/servers/local"} {
		if !strings.Contains(app.get(v1Root+p, 200).Body.String(), alias) {
			t.Fatal(p, "missing alias")
		}
	}
	app.request("PUT", path, map[string]string{"name": "越权"}, "", "", 401)
	a.start()
	prefix := b.pair(a.issue("manage"), "")
	if b.api.Peers.Directory().Servers[0].Name != alias {
		t.Fatal("pairing did not use the local name")
	}
	b.send("PUT", prefix+"/peers/name", map[string]string{"name": "远程改名"}, "", 404)
	newName := strings.Repeat("名", 64)
	a.send("PUT", path, map[string]string{"name": newName, "previous": alias}, "", 200)
	if b.api.Peers.Directory().Servers[0].Name != alias {
		t.Fatal("rename overwrote remote alias")
	}
	a.send("PUT", path, map[string]string{"name": "", "previous": newName}, "", 200)
	if d := a.api.Peers.Directory(); d.LocalName != "" || d.Hostname != host {
		t.Fatal("reset failed")
	}
}

func TestLocalNameVisibilityAndPairing(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	const path = "/api/peers/name"
	a.send("PUT", path, map[string]string{"name": "南区入口"}, "", 200)
	b.send("PUT", path, map[string]string{"name": "仅内部"}, "", 200)
	c.send("PUT", path, map[string]string{"name": "东区回连"}, "", 200)
	a.start()
	b.start()
	prefix := a.pair(b.issue("manage"), "南区手工备注")
	if a.api.Peers.Directory().Servers[0].Name != "南区手工备注" || b.api.Peers.Directory().Controllers[0].Name != "南区入口" {
		t.Fatal("explicit alias or controller label lost")
	}
	var inv peers.Invitation
	a.getResult(a.send("POST", "/api/peers/receive", map[string]string{}, "", 200), &inv)
	c.send("POST", "/api/peers/reverse", map[string]string{"code": inv.Code, "role": "read"}, "", 200)
	if a.api.Peers.Directory().Servers[1].Name != "东区回连" || c.api.Peers.Directory().Controllers[0].Name != "南区入口" {
		t.Fatal("reverse name defaults not applied")
	}
	var user struct{ Key string }
	a.getResult(a.send("POST", "/api/users", map[string]any{"name": "值班", "role": "manage", "servers": []string{strings.TrimPrefix(prefix, "/api/peers/servers/")}}, "", 200), &user)
	a.token = user.Key
	if strings.Contains(string(a.send("GET", "/api/peers", nil, "", 200)), "南区入口") {
		t.Fatal("local name disclosed to remote-only operator")
	}
	a.send("PUT", path, map[string]string{"name": "越权"}, "", 403)
}
