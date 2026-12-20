package api

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/meter"
	"realmctl/internal/model"
	"realmctl/internal/sshlink"
	"realmctl/internal/workflow"
)

func TestHealthSignalsAndStaleSamples(t *testing.T) {
	n := newNode(t)
	s := n.api
	open := func() int {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { l.Close() })
		return l.Addr().(*net.TCPAddr).Port
	}
	listen, remote := open(), open()
	rule := model.Rule{ID: "a", Enabled: true, TCP: true, UDP: true, ListenAddr: "127.0.0.1", ListenPort: listen, RemoteHost: "127.0.0.1", RemotePort: remote, Created: "2026-12-20"}
	if err := s.Engine.Store.Update(func(st *model.State) error { st.Rules = []model.Rule{rule}; return nil }); err != nil {
		t.Fatal(err)
	}
	p := workflow.Path{ID: integration.Random(16), Revision: "v", Enabled: true, TCP: true, UDP: true, ClientAddress: "entry", ClientHost: "127.0.0.1", ClientPort: listen, Hops: []workflow.Hop{
		{Server: "local", Port: listen, Rule: rule.ID, Host: rule.RemoteHost, Remote: remote, Fingerprint: workflow.Fingerprint(rule)}}}
	c := workflow.NewCatalog()
	c.Paths[p.ID] = p
	profile := workflow.Profile{AllowApps: true, ProbeEntry: true, ProbeTargets: true, Ports: []integration.Range{{Start: listen}}, Addresses: []workflow.Address{{Kind: "client", ID: "entry", Host: "127.0.0.1"}}, Targets: []workflow.Target{{Host: "127.0.0.1", Ports: []integration.Range{{Start: remote}}}}}
	c.Profiles["local"] = profile
	snap := NodeSummary{Role: "manage", Sync: "now", RealmRunning: true, Rules: []model.Rule{rule}, Live: meter.Live{Rules: map[string]meter.Rule{"a": {Listen: "ready"}}}}
	code := 200
	call := func() workflow.Sample {
		return s.measureWith(context.Background(), c, p, time.Second, func(context.Context, string) (NodeSummary, model.LinkedServer, int) {
			return snap, model.LinkedServer{}, code
		})
	}
	up := call()
	if up.State != "up" || up.UDP != "unverified" || up.Entry != "ok" || up.Hops[0].Target != "ok" {
		t.Fatal(up)
	}
	l := workflow.DefaultLimits()
	last := s.routeHealth.store(up, c, l)
	if last.LastSuccess == nil || last.Successes != 1 {
		t.Fatal(last)
	}
	if now := last.Current(p, last.Until); now.State != "unknown" || now.Code != "sample_expired" {
		t.Fatal(now)
	}
	code = 503
	if sample := call(); sample.State != "unknown" || sample.Code != "management_unavailable" {
		t.Fatal(sample)
	}
	code = 200
	snap.RealmRunning = false
	for i := 1; i <= 3; i++ {
		value := s.routeHealth.store(call(), c, l)
		if value.Failures != i || (i == 3) != (value.State == "down") {
			t.Fatal(value)
		}
	}
	snap.RealmRunning = true
	for i := 1; i <= 2; i++ {
		state := s.routeHealth.store(call(), c, l)
		if state.Successes != i || (i == 2) != (state.State == "up") {
			t.Fatal(state)
		}
	}
	snap.Live.Rules["a"] = meter.Rule{Paused: true}
	if v := call(); v.State != "paused" {
		t.Fatal(v)
	}
	snap.Rules[0].Name = "new name"
	if v := call(); v.State == "drift" {
		t.Fatal(v)
	}
	snap.Rules[0].RemotePort++
	if v := call(); v.State != "drift" || v.FailedHop != 1 {
		t.Fatal(v)
	}
	if err := s.flows.Update(func(catalog *workflow.Catalog) error { *catalog = c; return nil }); err != nil {
		t.Fatal(err)
	}
	s.flushHealth()
	if got := newHealth(workflow.Open(s.Engine.DataDir)).history(p.ID); len(got) != 6 {
		t.Fatal("lost samples", len(got))
	}
}
func TestPointAccessAndBoundedEvents(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("client.example.org"))
	g := scopedGrant("local")
	c := newClient(n, g)
	in := workflow.Intent{Paths: []workflow.PathEdit{hopPath("local", "local", "one", 20333, 30001)}}
	in.Paths[0].Spec.Hops = in.Paths[0].Spec.Hops[:1]
	job := order(t, c, in)
	id := job.Paths[0]
	other := newClient(n, g)
	path := v1Root + "/paths/" + id
	other.get(path, 404)
	other.get(path+"/health", 404)
	c.get(path+"/health", 200)
	c.request("POST", path+"/check", map[string]any{"host": "unauthorized.example.org"}, "", "", 400)
	other.request("POST", path+"/check", map[string]any{}, "", "", 404)
	c.request("POST", path+"/check", map[string]any{}, "", "", 202)
	if len(n.api.routeHealth.requests) != 1 {
		t.Fatal("duplicate check not coalesced")
	}
	endpoint := "/api/work/test-points"
	tag := quoteHash(n.api.flows.Read().Points)
	for _, u := range []string{"http://point.example.org", "https://127.0.0.1/x", "https://point.example.org/?key=123", "https://10.0.0.2", "https://user:pass@valid.example.org"} {
		owner(n).request("POST", endpoint, workflow.Point{Path: id, Name: "check", AllowApps: true, URL: u}, tag, "", 400)
	}
	owner(n).request("POST", endpoint, workflow.Point{Path: id, Name: "check", AllowApps: true, Public: true, URL: "https://point.example.org/ping"}, tag, "", 200)
	if strings.Contains(other.get(v1Root+"/test-points", 200).Body.String(), "point.example") {
		t.Fatal("leaked point")
	}
	out := c.get(v1Root+"/test-points", 200).Body.String()
	if !strings.Contains(out, "point.example") || strings.Contains(out, "192.0.2.6") || strings.Contains(out, "remote_host") || strings.Contains(out, "ssh") {
		t.Fatal(out)
	}
	for i := 0; i < 100; i++ {
		n.api.publishEvent(c.id, "path.down", id, "v", "down", []string{"local"}, false, true)
		n.api.publishEvent(c.id, "proposal.submitted", integration.Random(16), "v", "pending", []string{"local"}, true, false)
	}
	var rows struct{ Items []integration.Event }
	n.getResult(c.get(v1Root+"/events?limit=100", 200).Body.Bytes(), &rows)
	count := 0
	for _, v := range rows.Items {
		if v.Type == "path.down" {
			count++
		}
	}
	if count != 1 || len(rows.Items) > 60 {
		t.Fatal(count, len(rows.Items))
	}
	if strings.Contains(other.get(v1Root+"/events", 200).Body.String(), id) {
		t.Fatal("cross-app event")
	}
}
func TestConnectorSubmissionCannotApprove(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	g := scopedGrant("local")
	g.Mode = "request"
	app := createClient(n, integration.Registration{Name: "connector", Kind: "connector", Relay: "https://hooks.example.org/receive", Grants: []integration.Grant{g}, Expires: time.Now().Add(time.Hour)})
	a := n.api.apps.Read().Apps[app.id]
	data, _ := json.Marshal(singleRequest(20500))
	q := connectorRequest{ID: integration.Random(16), Body: data, Action: "proposals.preview", Expires: time.Now().Add(time.Minute)}
	run := func(status int) *integration.RelayReply {
		got := n.api.runConnectorRequest(context.Background(), a, q)
		if got.Status != status {
			t.Fatalf("%s %d %s", q.Action, got.Status, got.Body)
		}
		return got
	}
	v := run(200)
	q.Match = v.ETag
	q.Preview = strings.Trim(q.Match, `"`)
	q.Action = "changes.commit"
	run(403)
	q.Action = "proposals.submit"
	res := run(202)
	if !strings.Contains(string(res.Body), "pending") {
		t.Fatal(string(res.Body))
	}
	q.Action = "proposal.approve"
	run(400)
	if len(n.api.Engine.Store.Snapshot().Rules) > 0 {
		t.Fatal("mutated without approval")
	}
}

func TestQueuedProbesReauthorizeAndTestPointsStayPublic(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("client.example.org"))
	client := newClient(n, scopedGrant("local"))
	path := hopPath("local", "local", "single", 20334, 30001)
	path.Spec.Hops = path.Spec.Hops[:1]
	job := order(t, client, workflow.Intent{Paths: []workflow.PathEdit{path}})
	id := job.Paths[0]
	// Discard the automatic post-commit health check: the following probe
	// must be attributed to this app, not to an administrator.
	h := newHealth(n.api.flows)
	n.api.routeHealth = h
	client.request("POST", v1Root+"/paths/"+id+"/check", nil, "", "", 202)
	if len(h.requests) != 1 || h.requests[0].Actor.App != client.id {
		t.Fatal("not queued as application")
	}
	owner(n).request("POST", "/api/apps/"+client.id+"/pause", nil, "", "", 200)
	probe := h.requests[0]
	h.requests = nil
	n.api.runProbe(context.Background(), probe)
	if len(h.history(id)) != 0 || len(h.active) != 0 {
		t.Fatal("revoked app could trigger a probe")
	}
	n.api.portal.origin = "https://api.example.org:9443"
	if err := sshlink.UpdateInventory(n.api.Engine.DataDir, []string{"operator@ssh-only.example.org:2200"}, false); err != nil {
		t.Fatal(err)
	}
	if err := n.api.flows.Update(func(c *workflow.Catalog) error {
		otherID := integration.Random(16)
		c.Paths[otherID] = workflow.Path{ID: otherID, Hops: []workflow.Hop{{Host: "former-landing.example.org"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, host := range []string{"api.example.org", "SSH-only.EXAMPLE.org", "former-landing.example.org", "portal.local", "files.internal", "router.home.arpa", "127.1", "10.0.0.15", "192.0.2.6", "client.localhost"} {
		point := workflow.Point{Path: id, Name: "public", AllowApps: true, Public: true, URL: "https://" + host + "/ping", MaxBytes: 1000}
		if n.api.publicPoint(point, n.api.flows.Read()) {
			t.Fatal("unexpected published host", host)
		}
	}
}

func TestIdleHealthCheckpointsAndCorruption(t *testing.T) {
	s := newNode(t).api
	p := workflow.Path{ID: integration.Random(16), Revision: "r1", Enabled: true, TCP: true}
	if err := s.flows.Update(func(c *workflow.Catalog) error { c.Paths[p.ID] = p; return nil }); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	l := s.flows.Limits()
	if l.Auto {
		t.Fatal("health checks enabled on upgrade")
	}
	add := func(at time.Time) {
		s.routeHealth.store(workflow.Reading(p, at, l), s.flows.Read(), l)
	}
	count := func(n int) {
		t.Helper()
		rows, err := s.flows.Samples()
		if err != nil || len(rows[p.ID]) != n {
			t.Fatalf("expected %d samples, got %d: %v", n, len(rows[p.ID]), err)
		}
	}
	add(now)
	s.checkpointHealth(now, false)
	count(1)
	add(now.Add(time.Second))
	s.checkpointHealth(now.Add(5*time.Second), false)
	count(1)
	if len(s.routeHealth.history(p.ID)) != 2 {
		t.Fatal("new live reading missing")
	}
	s.checkpointHealth(now.Add(time.Minute), false)
	count(2)
	s.checkpointHealth(now.Add(31*24*time.Hour), false)
	count(0)
	if len(s.routeHealth.history(p.ID)) != 0 {
		t.Fatal("idle history left in memory")
	}

	add(now)
	s.flushHealth()
	count(1)
	if err := s.flows.Update(func(c *workflow.Catalog) error { delete(c.Paths, p.ID); return nil }); err != nil {
		t.Fatal(err)
	}
	s.checkpointHealth(now.Add(2*time.Minute), false)
	count(0)
	file := filepath.Join(s.Engine.DataDir, "workflows", "health.json")
	for _, payload := range []string{`{"broken":[`, `{"bad":[{"status":"up"}]}`, `null`} {
		if err := os.WriteFile(file, []byte(payload), 0600); err != nil {
			t.Fatal(err)
		}
		s.routeHealth = newHealth(s.flows)
		if !s.routeHealth.corrupt || len(s.routeHealth.samples) != 0 {
			t.Fatal("damaged history accepted")
		}
		s.routeHealth.dirty = true
		s.flushHealth()
		if raw, err := os.ReadFile(file); err != nil || string(raw) != payload {
			t.Fatal("damaged original lost")
		}
	}
}

func TestReadOnlyPathEventsRequireEveryHopAndTenant(t *testing.T) {
	l := newLab(t, "direct")
	in := l.two()
	in.Paths = in.Paths[:1]
	job := order(t, l.client, in)
	p := l.hub.api.flows.Read().Paths[job.Paths[0]]
	grant := func(id string) integration.Grant {
		return integration.Grant{Server: id, Mode: integration.ReadOnly, Paths: []string{p.ID}, Scopes: []string{"servers:read", "paths:read", "health:read", "events:read"}}
	}
	front, relay := grant("local"), grant(l.relayID)
	observer := newClient(l.hub, front, relay)
	half := newClient(l.hub, front)
	other := createClient(l.hub, integration.Registration{Name: "observer", Tenant: "other", Expires: time.Now().Add(time.Hour), Grants: []integration.Grant{front, relay}})
	restricted := grant(l.relayID)
	restricted.Policies = []integration.Policy{{Mode: integration.ReadOnly, Ports: []integration.Range{{Start: 30123}}}}
	limited := newClient(l.hub, front, restricted)
	l.hub.api.healthEvent(p, workflow.Sample{State: "down"})
	url := v1Root + "/events"
	for _, client := range []apiClient{half, other, limited} {
		if body := client.get(url, 200).Body.String(); strings.Contains(body, p.ID) {
			t.Fatal("unauthorized path event", body)
		}
	}
	if body := observer.get(url, 200).Body.String(); !strings.Contains(body, "path.down") || !strings.Contains(body, p.ID) || strings.Contains(body, l.client.id) || strings.Contains(body, "192.0.2.6") {
		t.Fatal("wrong observer projection", body)
	}
	order(t, l.client, workflow.Intent{Paths: []workflow.PathEdit{{Action: "delete", ID: p.ID}}})
	if body := observer.get(url, 200).Body.String(); !strings.Contains(body, "path.deleted") || strings.Contains(body, "path.down") || strings.Contains(body, "execution.") {
		t.Fatal("invalid deletion projection", body)
	}
}

func TestOAuthJobEventsBoundToSubmittingFamily(t *testing.T) {
	n := newNode(t)
	client := newClient(n, scopedGrant("local"))
	a := n.api.apps.Read().Apps[client.id]
	p := integration.Principal{Entry: a, Source: "oauth", Family: "family-1", Scopes: a.Scopes()}
	p.Kind = "oauth"
	d := integration.Delivery{Event: integration.Event{AppID: p.ID, Tenant: p.Tenant, Type: "proposal.submitted", Resource: integration.Random(16)}, Proposal: true, Servers: []string{"local"}, Authority: p.Generation, Boundary: workflow.Hash(identity(p))}
	c := n.api.flows.Read()
	if !allowedEvent(c, p, d) {
		t.Fatal("event not visible to submitting session")
	}
	p.Family = "family-2"
	if allowedEvent(c, p, d) {
		t.Fatal("job crossed authorization families")
	}
}

func TestFreshEvidenceForRepeatedChecks(t *testing.T) {
	h := newHealth(workflow.Open(t.TempDir()))
	requests := 0
	probe := func() checkResult {
		requests++
		if requests == 1 {
			return checkResult{code: "tcp_failed"}
		}
		return checkResult{code: "ok"}
	}
	check := func(after time.Time) string {
		return h.once(context.Background(), "next/IX/fingerprint", after, probe).code
	}
	if check(time.Time{}) != "tcp_failed" {
		t.Fatal("first failure not recorded")
	}
	first := time.Now()
	if check(time.Time{}) != "tcp_failed" || requests != 1 {
		t.Fatal("shared relay issued redundant checks")
	}
	if check(first) != "ok" || requests != 2 {
		t.Fatal("same cached failure counted twice")
	}
	if check(first) != "ok" || requests != 2 {
		t.Fatal("fresh result not shared with other routes")
	}
}
