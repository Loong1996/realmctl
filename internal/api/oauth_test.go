package api

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/model"
)

const testRedirect = "https://service.example.org/callback"

func oauthClient(n *node, subject string) apiClient {
	return createClient(n, integration.Registration{Name: "应用", Kind: "oauth", Subject: subject, Tenant: "test", Redirect: testRedirect, Expires: time.Now().Add(time.Hour), Grants: []integration.Grant{fullGrant("local")}})
}
func (c apiClient) form(path string, form url.Values, want int) *httptest.ResponseRecorder {
	c.n.t.Helper()
	r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	if path != "/oauth/finish" {
		r.SetBasicAuth(c.id, c.key)
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	c.n.handler.ServeHTTP(w, r)
	if w.Code != want {
		c.n.t.Fatalf("oauth request %s want %d got %d", path, want, w.Code)
	}
	return w
}
func formValue(w *httptest.ResponseRecorder, key string) string {
	var values map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &values)
	token, _ := values[key].(string)
	return token
}
func flow(c apiClient) (string, url.Values) {
	verifier := integration.Secret("v_")
	return verifier, url.Values{"response_type": {"code"}, "client_id": {c.id}, "redirect_uri": {testRedirect}, "scope": {"servers:read rules:read"}, "resource": {c.n.api.apiAudience()}, "state": {integration.Random(16)}, "code_challenge": {codeChallenge(verifier)}, "code_challenge_method": {"S256"}}
}
func (c apiClient) authorize(approve apiClient, accept bool) (string, string) {
	c.n.t.Helper()
	verifier, q := flow(c)
	w := c.get("/oauth/authorize?"+q.Encode(), 200)
	html := w.Body.String()
	code := regexp.MustCompile(`<strong>([0-9A-F-]{11})</strong>`).FindStringSubmatch(html)
	ticket := regexp.MustCompile(`name="ticket" value="([A-Za-z0-9_-]+)"`).FindStringSubmatch(html)
	if len(code) != 2 || len(ticket) != 2 || strings.Contains(html, c.key) {
		c.n.t.Fatal("missing challenge")
	}
	form := url.Values{"ticket": {ticket[1]}}
	c.form("/oauth/finish", form, 200)
	if approve.key != c.n.token {
		owner(c.n).request("POST", "/api/authorizations/approve", map[string]string{"code": code[1]}, "", "", 400)
	}
	op := "approve"
	if !accept {
		op = "deny"
	}
	approve.request("POST", "/api/authorizations/"+op, map[string]string{"code": code[1]}, "", "", 200)
	approve.request("POST", "/api/authorizations/"+op, map[string]string{"code": code[1]}, "", "", 400)
	result := c.form("/oauth/finish", form, 303)
	redirect, err := url.Parse(result.Header().Get("Location"))
	if err != nil || redirect.Query().Get("state") != q.Get("state") || redirect.Query().Get("iss") != c.n.api.portal.origin || redirect.Host != "service.example.org" {
		c.n.t.Fatal("incorrect redirect")
	}
	c.form("/oauth/finish", form, 400)
	if !accept && redirect.Query().Get("error") != "access_denied" {
		c.n.t.Fatal("unhandled rejection")
	}
	return redirect.Query().Get("code"), verifier
}
func exchangeForm(code, verifier string) url.Values {
	return url.Values{"grant_type": {"authorization_code"}, "redirect_uri": {testRedirect}, "code": {code}, "code_verifier": {verifier}}
}
func TestOAuthLifecycle(t *testing.T) {
	n := newNode(t)
	c := oauthClient(n, "owner")
	c.get(v1Root+"/servers", 401)
	for field, val := range map[string]string{"code_challenge_method": "plain", "state": "", "resource": "https://another.example/api", "redirect_uri": testRedirect + "/other", "scope": "servers:read admin", "code_challenge": "abc"} {
		_, q := flow(c)
		q.Set(field, val)
		w := c.get("/oauth/authorize?"+q.Encode(), 400)
		if w.Header().Get("Location") != "" {
			t.Fatal("unsafe redirect")
		}
	}
	if code, _ := c.authorize(owner(n), false); code != "" {
		t.Fatal("issued after denial")
	}
	code, verifier := c.authorize(owner(n), true)
	c.form("/oauth/token", exchangeForm(code, integration.Secret("x_")), 400)
	c.form("/oauth/token", exchangeForm(code, verifier), 400)
	code, verifier = c.authorize(owner(n), true)
	f := exchangeForm(code, verifier)
	w := c.form("/oauth/token", f, 200)
	user := apiClient{n: n, key: formValue(w, "access_token")}
	user.get(v1Root+"/servers", 200)
	user.get(v1Root+"/servers/local/metrics", 403)
	user.get("/api/session", 401)
	if !strings.HasPrefix(user.key, "rca_") || formValue(w, "scope") != "servers:read rules:read" {
		t.Fatal("invalid grant")
	}
	c.form("/oauth/token", f, 400)
	user.get(v1Root+"/servers", 401)
	code, verifier = c.authorize(owner(n), true)
	w = c.form("/oauth/token", exchangeForm(code, verifier), 200)
	refresh := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {formValue(w, "refresh_token")}, "scope": {"servers:read rules:read rules:toggle"}}
	c.form("/oauth/token", refresh, 400)
	refresh.Set("scope", "servers:read")
	w2 := c.form("/oauth/token", refresh, 200)
	user.key = formValue(w2, "access_token")
	user.get(v1Root+"/servers", 200)
	user.get(v1Root+"/servers/local/rules", 403)
	original := apiClient{n: n, key: formValue(w, "access_token")}
	original.get(v1Root+"/servers", 401)
	c.form("/oauth/token", refresh, 400)
	user.get(v1Root+"/servers", 401)
}
func TestOAuthDeviceAccount(t *testing.T) {
	n := newNode(t)
	var issued struct {
		User model.Operator
		Key  string
	}
	n.getResult(n.send("POST", "/api/users", map[string]any{"name": "test", "role": "manage", "servers": []string{"local"}}, "", 200), &issued)
	subject := apiClient{n: n, key: issued.Key}
	client := oauthClient(n, issued.User.ID)
	auth := client.form("/oauth/device_authorization", url.Values{}, 200)
	grant := url.Values{"grant_type": {deviceGrant}, "device_code": {formValue(auth, "device_code")}}
	for _, reason := range []string{"authorization_pending", "slow_down"} {
		if formValue(client.form("/oauth/token", grant, 400), "error") != reason {
			t.Fatal("poll control")
		}
	}
	auth = client.form("/oauth/device_authorization", url.Values{}, 200)
	subject.request("POST", "/api/authorizations/approve", map[string]string{"code": formValue(auth, "user_code")}, "", "", 200)
	grant.Set("device_code", formValue(auth, "device_code"))
	tokens := client.form("/oauth/token", grant, 200)
	access := formValue(tokens, "access_token")
	user := apiClient{n: n, key: access}
	user.get(v1Root+"/servers", 200)
	client.form("/oauth/revoke", url.Values{"token": {access}}, 200)
	user.get(v1Root+"/servers", 401)
	code, verifier := client.authorize(subject, true)
	tokens = client.form("/oauth/token", exchangeForm(code, verifier), 200)
	user.key = formValue(tokens, "access_token")
	user.get(v1Root+"/servers", 200)
	n.send("POST", "/api/users/"+issued.User.ID+"/rotate", nil, "", 200)
	user.get(v1Root+"/servers", 401)
}

func TestOAuthDowngradeCannotResurrect(t *testing.T) {
	n := newNode(t)
	user := func(role string) map[string]any {
		return map[string]any{"name": "test", "role": role, "servers": []string{"local"}}
	}
	var issued struct {
		User model.Operator
		Key  string
	}
	n.getResult(n.send("POST", "/api/users", user("manage"), "", 200), &issued)
	subject := apiClient{n: n, key: issued.Key}
	client := oauthClient(n, issued.User.ID)
	code, verifier := client.authorize(subject, true)
	data := client.form("/oauth/token", exchangeForm(code, verifier), 200)
	session := apiClient{n: n, key: formValue(data, "access_token")}
	session.get(v1Root+"/servers", 200)
	n.send("PUT", "/api/users/"+issued.User.ID, user("read"), "", 200)
	session.get(v1Root+"/servers", 401)
	n.send("PUT", "/api/users/"+issued.User.ID, user("manage"), "", 200)
	session.get(v1Root+"/servers", 401)
	client.form("/oauth/token", url.Values{"grant_type": {"refresh_token"}, "refresh_token": {formValue(data, "refresh_token")}}, 400)
}
