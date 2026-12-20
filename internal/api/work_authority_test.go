package api

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
)

func reviewer(t *testing.T, n *node, name string, servers ...string) (apiClient, model.Operator) {
	t.Helper()
	var got struct {
		Key  string
		User model.Operator
	}
	n.getResult(n.send("POST", "/api/users", map[string]any{"name": name, "role": "manage", "servers": servers, "can_approve": true}, "", 200), &got)
	if !got.User.Approve || got.Key == "" {
		t.Fatal("no independent approver")
	}
	return apiClient{n: n, key: got.Key}, got.User
}
func TestReviewerScopeAndRevocationBeforeExecution(t *testing.T) {
	l := newLab(t, "request")
	partial, _ := reviewer(t, l.hub, "front-only", "local")
	complete, user := reviewer(t, l.hub, "approver", "local", l.edgeID, l.relayID)
	in := l.two()
	task := submitTicket(t, l.client, "proposals", in, planned(t, l.client, "changes", in, 200), integration.Random(16), 202)
	if !strings.Contains(partial.get("/api/work/requests", 200).Body.String(), `"pending":0`) {
		t.Fatal("unscoped count")
	}
	partial.get("/api/work/requests/"+task.ID, 404)
	partial.request("POST", "/api/work/review", review(l.client, task), "", "", 403)
	complete.get("/api/work/requests/"+task.ID+"?verify=1", 200)
	complete.get("/api/work/resources", 403)
	complete.request("POST", "/api/work/review", review(l.client, task), "", "", 200)
	owner(l.hub).request("PUT", "/api/users/"+user.ID, map[string]any{"name": user.Name, "role": "manage", "servers": []string{"local"}, "can_approve": true}, "", "", 200)
	execute(t, l.hub, task.ID, "start", "conflict")
	for _, node := range []*node{l.hub, l.ix, l.second} {
		if len(node.api.Engine.Store.Snapshot().Rules) != 0 {
			t.Fatal("applied after reviewer lost access")
		}
	}
}
func TestDelegatedAppCannotSelfReviewOrOutliveAuthorization(t *testing.T) {
	for _, mode := range []string{"active", "revoke", "downscope"} {
		t.Run(mode, func(t *testing.T) {
			n := newNode(t)
			appProfile(t, n, "local", inventory("front.example.org"))
			delegate, user := reviewer(t, n, "operator", "local")
			g := scopedGrant("local")
			g.Mode = "request"
			oauth := createClient(n, integration.Registration{Name: "device grant", Kind: "oauth", Subject: user.ID, Tenant: "synthetic", Redirect: testRedirect, Grants: []integration.Grant{g}, Expires: time.Now().Add(time.Hour)})
			auth := oauth.form("/oauth/device_authorization", url.Values{}, 200)
			delegate.request("POST", "/api/authorizations/approve", map[string]string{"code": formValue(auth, "user_code")}, "", "", 200)
			tokens := oauth.form("/oauth/token", url.Values{"grant_type": {deviceGrant}, "device_code": {formValue(auth, "device_code")}}, 200)
			app := apiClient{n: n, key: formValue(tokens, "access_token"), id: oauth.id}
			in := singleRequest(20577)
			view := planned(t, app, "changes", in, 200)
			submitTicket(t, app, "changes", in, view, integration.Random(16), 403)
			job := submitTicket(t, app, "proposals", in, view, integration.Random(16), 202)
			app.request("POST", "/api/work/review", review(app, job), "", "", 401)
			delegate.request("POST", "/api/work/review", review(app, job), "", "", 403)
			owner(n).request("POST", "/api/work/review", review(app, job), "", "", 200)
			switch mode {
			case "active":
				execute(t, n, job.ID, "start", "success")
				return
			case "revoke":
				oauth.form("/oauth/revoke", url.Values{"token": {app.key}}, 200)
			case "downscope":
				updated := oauth.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {formValue(tokens, "refresh_token")}, "scope": {"servers:read rules:read"}}, 200)
				reduced := apiClient{n: n, id: app.id, key: formValue(updated, "access_token")}
				reduced.get(v1Root+"/operations/"+job.ID, 404)
			}
			execute(t, n, job.ID, "start", "conflict")
			if len(n.api.Engine.Store.Snapshot().Rules) != 0 {
				t.Fatal("delegation no longer current")
			}
		})
	}
}

func TestExactAdmissionBoundsAndRateWindows(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("front.example.org"))
	g := scopedGrant("local")
	c := newClient(n, g)
	body := workflow.Intent{Rules: []workflow.RuleGroup{{Server: "local"}}}
	for i := 0; i < 128; i++ {
		body.Rules[0].Changes = append(body.Rules[0].Changes, ops.RuleEdit{Rule: sampleEdit(26000 + i), Action: "create"})
	}
	view := planned(t, c, "changes", body, 200)
	if view.Actions != 128 {
		t.Fatal("missing actions")
	}
	job := submitTicket(t, c, "changes", body, view, integration.Random(16), 202)
	execute(t, n, job.ID, "start", "success")
	body.Rules[0].Changes = append(body.Rules[0].Changes, ops.RuleEdit{Rule: sampleEdit(27200), Action: "create"})
	planned(t, c, "changes", body, 413)
	oversized := workflow.Intent{Paths: make([]workflow.PathEdit, 51)}
	for i := range oversized.Paths {
		oversized.Paths[i] = workflow.PathEdit{ID: fmt.Sprintf("%032x", i), Action: "delete"}
	}
	planned(t, c, "paths", oversized, 413)
	tooMany := workflow.Intent{Rules: make([]workflow.RuleGroup, 13)}
	for i := range tooMany.Rules {
		tooMany.Rules[i] = workflow.RuleGroup{Server: fmt.Sprintf("%064x", i), Changes: []ops.RuleEdit{{Action: "create", Rule: sampleEdit(22000 + i)}}}
	}
	planned(t, c, "changes", tooMany, 413)
	var limiter writeLimiter
	p := integration.Principal{}
	p.ID, p.Tenant = "app", "tenant-a"
	at := time.Now()
	limits := workflow.DefaultLimits()
	freed := []func(){}
	for i := 0; i < 2; i++ {
		done, ok := limiter.acquire(at, limits, p, "192.0.2.1:3000", 1)
		if !ok {
			t.Fatal("unexpected refusal", i)
		}
		freed = append(freed, done)
	}
	if _, ok := limiter.acquire(at, limits, p, "192.0.2.1:3001", 1); ok {
		t.Fatal("concurrency bypass")
	}
	for _, release := range freed {
		release()
	}
	if _, ok := limiter.acquire(at, limits, p, "192.0.2.1:3002", 4); ok {
		t.Fatal("weight bypass")
	}
	if release, ok := limiter.acquire(at.Add(6*time.Second), limits, p, "192.0.2.1:3003", 4); !ok {
		t.Fatal("refill failed")
	} else {
		release()
	}
	for i := 0; i < 10000; i++ {
		limiter.record(fmt.Sprintf("test-%05d", i), 429)
	}
	if len(limiter.buckets) > 4096 {
		t.Fatal("unbounded buckets")
	}
}
