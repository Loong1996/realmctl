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

	res = post("/api/rules", `{"listen_addr":"0.0.0.0","listen_port":443,"remote_host":"203.0.113.8","remote_port":8443,"tcp":true,"udp":true}`)
	var denied map[string]string
	_ = json.NewDecoder(res.Body).Decode(&denied)
	res.Body.Close()
	if res.StatusCode == 200 {
		t.Fatal("rule without port whitelist should fail")
	}

	res = post("/api/allows", `{"kind":"port","value":"443","enabled":true}`)
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("allow status %d", res.StatusCode)
	}

	res = post("/api/rules", `{"listen_addr":"0.0.0.0","listen_port":443,"remote_host":"203.0.113.8","remote_port":8443,"tcp":true,"udp":true,"enabled":true}`)
	defer res.Body.Close()
	if res.StatusCode != 200 {
		var msg map[string]string
		_ = json.NewDecoder(res.Body).Decode(&msg)
		t.Fatalf("rule status %d %s", res.StatusCode, msg["error"])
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
