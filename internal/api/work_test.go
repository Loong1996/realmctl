package api

import (
	"encoding/json"
	"realmctl/internal/integration"
	"realmctl/internal/ops"
	"realmctl/internal/workflow"
	"strings"
	"testing"
	"time"
)

type ticket struct {
	ID       string `json:"id"`
	Revision string `json:"revision"`
	Preview  string `json:"preview_id"`
	Approval bool   `json:"requires_approval"`
	Actions  int    `json:"actions"`
	Count    int    `json:"path_count"`
	Status   string `json:"status"`
}

func planned(t *testing.T, c apiClient, kind string, in workflow.Intent, want int) ticket {
	t.Helper()
	res := c.request("POST", v1Root+"/"+kind+"/preview", in, "", "", want)
	var row ticket
	if want >= 400 {
		var pr struct {
			Status int
			Code   string
		}
		c.n.getResult(res.Body.Bytes(), &pr)
		if pr.Status != want || pr.Code == "" {
			t.Fatal(pr)
		}
		return row
	}
	c.n.getResult(res.Body.Bytes(), &row)
	if want == 200 && (row.Preview == "" || res.Header().Get("ETag") != `"`+row.Preview+`"`) {
		t.Fatal(res.Body.String())
	}
	return row
}
func submitTicket(t *testing.T, c apiClient, kind string, in workflow.Intent, view ticket, key string, want int) ticket {
	t.Helper()
	r := c.request("POST", v1Root+"/"+kind, in, `"`+view.Preview+`"`, key, want, view.Preview)
	var j ticket
	if want >= 400 {
		var pr struct {
			Status int
			Code   string
		}
		c.n.getResult(r.Body.Bytes(), &pr)
		if pr.Status != want || pr.Code == "" {
			t.Fatal(pr)
		}
		return j
	}
	c.n.getResult(r.Body.Bytes(), &j)
	if want == 202 && (j.ID == "" || j.Revision == "" || r.Header().Get("Location") != v1Root+"/operations/"+j.ID) {
		t.Fatal(r.Body.String())
	}
	return j
}
func review(c apiClient, j ticket) reviewInput {
	return reviewInput{Items: []reviewItem{{ID: j.ID, Revision: j.Revision}}, Decision: "approve", Confirm: true, Actions: j.Actions, Paths: j.Count}
}
func singleRequest(port int) workflow.Intent {
	return workflow.Intent{Rules: []workflow.RuleGroup{{Server: "local", Changes: []ops.RuleEdit{{Action: "create", Rule: sampleEdit(port)}}}}}
}
func TestProposalRequiresIndependentDecision(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	g := scopedGrant("local")
	g.Mode = "request"
	c := newClient(n, g)
	intent := singleRequest(20100)
	view := planned(t, c, "changes", intent, 200)
	if !view.Approval {
		t.Fatal(view)
	}
	submitTicket(t, c, "changes", intent, view, integration.Random(16), 403)
	key := integration.Random(16)
	j := submitTicket(t, c, "proposals", intent, view, key, 202)
	if j.Status != "pending" {
		t.Fatal(j)
	}
	path := v1Root + "/proposals/" + j.ID
	c.get(path, 200)
	c.get(v1Root+"/operations/"+j.ID, 200)
	c.get(v1Root+"/proposals?limit=1", 200)
	c.get(v1Root+"/proposals?limit=500", 400)
	if n.api.flows.Usage(time.Now(), c.id, "default").Own != 1 {
		t.Fatal("wrong count")
	}
	raw := owner(n).get("/api/work/requests/"+j.ID+"?verify=1", 200).Body.String()
	if !strings.Contains(raw, `"can_review":true`) {
		t.Fatal(raw)
	}
	c.request("POST", "/api/work/review", review(c, j), "", "", 401)
	c.request("POST", path+"/approve", map[string]bool{"confirm": true}, "", "", 404)
	o := newClient(n, g)
	o.get(path, 404)
	o.get(v1Root+"/operations/"+j.ID, 404)
	same := submitTicket(t, c, "proposals", intent, view, key, 202)
	if same.ID != j.ID {
		t.Fatal(same)
	}
	submitTicket(t, c, "proposals", singleRequest(20101), view, key, 409)
	wrong := review(c, j)
	wrong.Actions++
	owner(n).request("POST", "/api/work/review", wrong, "", "", 409)
	if len(n.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("wrote before approval")
	}
	owner(n).request("POST", "/api/work/review", review(c, j), "", "", 200)
	owner(n).request("POST", "/api/work/review", review(c, j), "", "", 409)
	actual, err := n.api.flows.Get(j.ID)
	if err != nil || actual.Status != "approved" || !n.api.approvalLive(actual) {
		t.Fatal(actual.Status, err)
	}
	c.request("POST", path+"/cancel", map[string]any{}, `"`+actual.Revision+`"`, "", 409)
}
func TestRevokedProposalAndCancel(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	g := scopedGrant("local")
	g.Mode = "request"
	c := newClient(n, g)
	for i := 0; i < 2; i++ {
		in := singleRequest(20110 + i)
		view := planned(t, c, "proposals", in, 200)
		j := submitTicket(t, c, "proposals", in, view, integration.Random(16), 202)
		if i == 0 {
			c.request("POST", v1Root+"/proposals/"+j.ID+"/cancel", map[string]any{}, `"`+j.Revision+`"`, "", 200)
			row, _ := n.api.flows.Get(j.ID)
			if row.Status != "cancelled" {
				t.Fatal(row.Status)
			}
		} else {
			owner(n).request("DELETE", "/api/apps/"+c.id, nil, "", "", 200)
			owner(n).request("POST", "/api/work/review", review(c, j), "", "", 200)
			row, _ := n.api.flows.Get(j.ID)
			if row.Status != "conflict" || row.Reason != "authorization_changed" {
				t.Fatal(row.Status, row.Reason)
			}
		}
	}
	if len(n.api.Engine.Store.Snapshot().Rules) != 0 {
		t.Fatal("revocation ignored")
	}
}
func TestRequestAbuseLimits(t *testing.T) {
	n := newNode(t)
	appProfile(t, n, "local", inventory("edge.example.org"))
	g := scopedGrant("local")
	g.Mode = "request"
	c := newClient(n, g)
	body := singleRequest(20200)
	view := planned(t, c, "proposals", body, 200)
	first := submitTicket(t, c, "proposals", body, view, integration.Random(16), 202)
	for i := 0; i < 4; i++ {
		j := submitTicket(t, c, "proposals", body, view, integration.Random(16), 202)
		if j.ID != first.ID {
			t.Fatal(j)
		}
	}
	r := c.request("POST", v1Root+"/proposals", body, `"`+view.Preview+`"`, integration.Random(16), 429, view.Preview)
	if r.Header().Get("Retry-After") == "" {
		t.Fatal("missing Retry-After")
	}
	rotated := owner(n).request("POST", "/api/apps/"+c.id+"/rotate", nil, "", "", 200)
	var token struct{ Key string }
	json.Unmarshal(rotated.Body.Bytes(), &token)
	c.key = token.Key
	view = planned(t, c, "proposals", body, 200)
	submitTicket(t, c, "proposals", body, view, integration.Random(16), 429)
	other := newClient(n, g)
	view = planned(t, other, "proposals", body, 200)
	submitTicket(t, other, "proposals", body, view, integration.Random(16), 202)
	c.request("POST", v1Root+"/proposals", make([]byte, 256<<10+1), "", "", 413)
	if len(n.api.flows.List()) != 2 {
		t.Fatal("queue flooded")
	}
}
