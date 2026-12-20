package api

import (
	"testing"
	"time"

	"realmctl/internal/integration"
)

func TestPermanentAPIKey(t *testing.T) {
	n := newNode(t)
	admin := owner(n)
	request := map[string]any{"name": "长期监控", "kind": "service", "grants": []integration.Grant{fullGrant("local")}}
	api := "/api/apps"
	admin.request("POST", api, request, "", "", 400)
	request["permanent"] = true
	request["expires_at"] = time.Now().UTC().Add(time.Hour)
	admin.request("POST", api, request, "", "", 400)
	delete(request, "expires_at")
	created := admin.request("POST", api, request, "", "", 200)
	var credentials struct{ ID, Key string }
	n.getResult(created.Body.Bytes(), &credentials)
	client := apiClient{n: n, id: credentials.ID, key: credentials.Key}
	check := func(permanent bool) {
		t.Helper()
		var result map[string]any
		n.getResult(client.get(v1Root+"/capabilities", 200).Body.Bytes(), &result)
		flag, _ := result["permanent"].(bool)
		if expiry, ok := result["expires_at"]; !ok || (expiry == nil) != permanent || flag != permanent {
			t.Fatalf("unexpected capabilities lifetime %v", result)
		}
		client.get(v1Root+"/servers/local/rules", 200)
	}
	path := api + "/" + credentials.ID
	check(true)
	store := integration.Open(n.api.Engine.DataDir)
	if _, ok := store.Read().Authenticate(client.key, "", time.Now().AddDate(100, 0, 0)); !ok {
		t.Fatal("key did not survive restart and passage of time")
	}
	admin.request("POST", path+"/pause", nil, "", "", 200)
	client.get(v1Root+"/servers", 401)
	admin.request("POST", path+"/resume", nil, "", "", 200)
	check(true)
	row := admin.request("POST", path+"/rotate", nil, "", "", 200)
	client.get(v1Root+"/servers", 401)
	n.getResult(row.Body.Bytes(), &credentials)
	client.key = credentials.Key
	check(true)
	request["permanent"] = false
	request["expires_at"] = time.Now().UTC().Add(time.Hour)
	admin.request("PUT", path, request, "", "", 200)
	check(false)
	if _, ok := n.api.apps.Read().Authenticate(client.key, "", time.Now().Add(2*time.Hour)); ok {
		t.Fatal("new expiration not enforced")
	}
	request["permanent"] = true
	delete(request, "expires_at")
	admin.request("PUT", path, request, "", "", 200)
	check(true)
	admin.request("DELETE", path, nil, "", "", 200)
	client.get(v1Root+"/servers", 401)
}

func TestPermanentOAuthKeepsShortLivedTokens(t *testing.T) {
	n := newNode(t)
	client := createClient(n, integration.Registration{
		Name: "长期客户端", Kind: "oauth", Redirect: testRedirect, Permanent: true,
		Grants: []integration.Grant{fullGrant("local")},
	})
	start := time.Now()
	code, verifier := client.authorize(owner(n), true)
	response := client.form("/oauth/token", exchangeForm(code, verifier), 200)
	user := apiClient{n: n, key: formValue(response, "access_token")}
	user.get(v1Root+"/servers", 200)
	var result struct {
		Expires   time.Time `json:"expires_at"`
		Permanent bool      `json:"permanent"`
	}
	n.getResult(user.get(v1Root+"/capabilities", 200).Body.Bytes(), &result)
	if result.Permanent || !result.Expires.After(start) || result.Expires.After(time.Now().Add(10*time.Minute)) {
		t.Fatalf("client lifetime was applied to OAuth token %+v", result)
	}
	state := n.api.apps.Read()
	token := state.Tokens[integration.Digest(user.key)]
	if !result.Expires.Equal(token.Expires) || !token.RefreshExpires.After(start) || token.RefreshExpires.After(time.Now().Add(30*24*time.Hour)) {
		t.Fatal("incorrect token lifetime")
	}
	if _, ok := state.Authenticate(user.key, n.api.apiAudience(), result.Expires); ok {
		t.Fatal("expired access token authenticated")
	}
}

func TestPermanentConnectorKeepsRequestDeadlines(t *testing.T) {
	n := newNode(t)
	client := createClient(n, integration.Registration{Name: "长期连接器", Kind: "connector", Relay: "https://hooks.example.org/jobs", Permanent: true,
		Grants: []integration.Grant{fullGrant("local")}})
	a := n.api.apps.Read().Apps[client.id]
	req := connectorRequest{Action: "capabilities", ID: integration.Random(16), Expires: time.Now().Add(time.Minute)}
	resp := n.api.runConnectorRequest(t.Context(), a, req)
	if resp == nil || resp.Status != 200 {
		t.Fatal("connector did not run")
	}
	var result map[string]any
	n.getResult(resp.Body, &result)
	if result["permanent"] != true || result["expires_at"] != nil {
		t.Fatal("missing permanent capability")
	}
	req.Expires = time.Now().Add(3 * time.Minute)
	if r := n.api.runConnectorRequest(t.Context(), a, req); r == nil || r.Status != 400 {
		t.Fatal("permanent registration accepted overlong connector request")
	}
	owner(n).request("POST", "/api/apps/"+client.id+"/pause", nil, "", "", 200)
	if n.api.connectorValid(a) {
		t.Fatal("paused connector remains valid")
	}
}

func TestPermanentWebhookAndExpirationNotice(t *testing.T) {
	n := newNode(t)
	c := createClient(n, integration.Registration{Name: "长期订阅", Permanent: true, Grants: []integration.Grant{fullGrant("local")}})
	path := "/api/apps/" + c.id
	owner(n).request("PUT", path+"/webhook", map[string]any{"url": "https://events.example.org/notify", "events": []string{"grant.expiring"}}, "", "", 200)
	now := time.Now()
	n.api.expiringEvents(now)
	if len(n.api.apps.Read().Deliveries) != 0 {
		t.Fatal("permanent credential has an expiry warning")
	}
	owner(n).request("POST", path+"/test", nil, "", "", 200)
	if len(n.api.apps.Read().Deliveries) != 1 {
		t.Fatal("dropped a live permanent webhook")
	}
}
