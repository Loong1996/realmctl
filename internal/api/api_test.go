package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"realmctl/internal/engine"
	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/store"
	"realmctl/internal/supervise"
)

type noopRun struct{}

func (noopRun) Reconcile(supervise.RunSpec) supervise.RunStatus { return supervise.RunStatus{} }
func (noopRun) Stop()                                           {}

func TestAPIAuthAndRule(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New(dir, dir, st, func(context.Context, string, []string) ([]string, error) {
		return nil, nil
	}, noopRun{})
	eng.Apply = func(context.Context, firewall.Plan, string, string) firewall.Status {
		return firewall.Status{Applied: true, Backend: "nft"}
	}
	ts := httptest.NewServer(New(eng).Handler())
	defer ts.Close()
	token := st.Snapshot().Settings.Token

	res, err := http.Get(ts.URL + "/api/rules")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d", res.StatusCode)
	}

	post := func(path string, payload string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader([]byte(payload)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	res = post("/api/rules", `{"listen_addr":"0.0.0.0","listen_port":443,"remote_host":"203.0.113.8","remote_port":8443,"tcp":true,"udp":true,"enabled":true}`)
	defer res.Body.Close()
	if res.StatusCode != 200 {
		var msg map[string]string
		_ = json.NewDecoder(res.Body).Decode(&msg)
		t.Fatalf("rule status %d %s", res.StatusCode, msg["error"])
	}

	var rule struct{ ID string }
	if err := json.NewDecoder(res.Body).Decode(&rule); err != nil || rule.ID == "" {
		t.Fatalf("rule ID %q, err %v", rule.ID, err)
	}
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/overview", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	summary, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer summary.Body.Close()
	var overview struct {
		RuleCount  int  `json:"rule_count"`
		AllowCount *int `json:"allow_count"`
		Paths      []struct{ ID string }
	}
	if err := json.NewDecoder(summary.Body).Decode(&overview); err != nil {
		t.Fatal(err)
	}
	if overview.RuleCount != 1 || overview.AllowCount == nil || *overview.AllowCount != 0 ||
		len(overview.Paths) != 1 || overview.Paths[0].ID != rule.ID {
		t.Fatalf("unexpected overview %+v", overview)
	}

	page, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(page.Body)
	if !bytes.Contains(buf.Bytes(), []byte("realmctl")) {
		t.Fatal("page missing product name")
	}
}

func TestToggleRequiresExplicitState(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New(dir, dir, st, nil, noopRun{})
	eng.Apply = nil
	if err := st.Update(func(s *model.State) error {
		s.Settings.Firewall = "nft"
		s.Rules = []model.Rule{{ID: "rule", Name: "网站", Enabled: true, TCP: true, ListenAddr: "0.0.0.0",
			ListenPort: 8443, RemoteHost: "192.0.2.2", RemotePort: 9043}}
		s.Allows = []model.Allow{{ID: "allow", Kind: "ip", Enabled: true, Value: "192.0.2.1", Remark: "家庭"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := New(eng).Handler()
	for _, path := range []string{"/api/rules/rule", "/api/allows/allow"} {
		for _, tc := range []struct {
			auth bool
			body string
			want int
		}{
			{false, `{"enabled":false}`, http.StatusUnauthorized},
			{true, `{}`, http.StatusBadRequest},
			{true, `{"enabled":null}`, http.StatusBadRequest},
			{true, `{"enabled":"false"}`, http.StatusBadRequest},
			{true, `{"enabled":false}`, http.StatusOK},
		} {
			req := httptest.NewRequest(http.MethodPatch, path, bytes.NewBufferString(tc.body))
			if tc.auth {
				req.Header.Set("Authorization", "Bearer "+st.Snapshot().Settings.Token)
			}
			res := httptest.NewRecorder()
			h.ServeHTTP(res, req)
			if res.Code != tc.want {
				t.Fatalf("%s %s: got %d, want %d", path, tc.body, res.Code, tc.want)
			}
		}
	}
	final := st.Snapshot()
	rule, allow := final.Rules[0], final.Allows[0]
	if rule.Enabled || rule.RemotePort != 9043 || !rule.TCP || rule.UDP || allow.Enabled || allow.Value != "192.0.2.1" || allow.Remark != "家庭" {
		t.Fatalf("toggle changed other fields: %+v, %+v", rule, allow)
	}
}
