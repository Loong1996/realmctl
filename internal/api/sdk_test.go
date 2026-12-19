package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"realmctl/internal/integration"
)

// Optional end-to-end test using the distributed SDK sources. No real
// credentials, node directory, Realm process or host firewall is used.
func TestSDKs(t *testing.T) {
	if os.Getenv("REALMCTL_TEST_SDK") != "1" {
		t.Skip("set REALMCTL_TEST_SDK=1 with Python 3.9+ and Node 24+")
	}
	n := newNode(t)
	c := newClient(n, fullGrant("local"))
	oauth := oauthClient(n, "owner")
	ctl := httptest.NewServer(n.handler)
	defer ctl.Close()
	ts := httptest.NewUnstartedServer(nil)
	origin := "https://" + ts.Listener.Addr().String()
	h, err := n.api.IntegrationHandler(origin)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var mu sync.Mutex
	var traces []map[string]any
	ts.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Never record credentials, OAuth responses, or unbounded streams.
		if !strings.HasPrefix(r.URL.Path, v1Root+"/") || r.URL.Path == v1Root+"/stream" || r.URL.Path == v1Root+"/openapi.yaml" {
			h.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		mu.Lock()
		defer mu.Unlock()
		traces = append(traces, map[string]any{"path": strings.TrimPrefix(r.URL.Path, v1Root), "method": strings.ToLower(r.Method), "status": rec.Code,
			"mime": strings.Split(rec.Header().Get("Content-Type"), ";")[0], "body": json.RawMessage(rec.Body.Bytes()), "tag": rec.Header().Get("ETag"),
			"location": rec.Header().Get("Location"), "rid": rec.Header().Get("X-Request-ID"), "cache": rec.Header().Get("Cache-Control")})
	})
	ts.StartTLS()
	defer ts.Close()
	ca := filepath.Join(dir, "ca.pem")
	if err = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ts.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if u, e := url.Parse(ctl.URL); e != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("expected loopback")
	}
	keyfile := filepath.Join(dir, "key")
	if err = os.WriteFile(keyfile, []byte(c.key), 0600); err != nil {
		t.Fatal(err)
	}
	// Verify both SDKs against the exact request produced by the Go sender.
	hookKey := integration.Secret("rcw_")
	event := integration.Event{ID: integration.Random(16), Time: time.Now().UTC(), Type: "server.offline", AppID: c.id, Server: "local"}
	body, _ := json.Marshal(event)
	signed, err := signedRequest(context.Background(), "https://events.example.org/hook", hookKey, event.ID, body)
	if err != nil {
		t.Fatal(err)
	}
	fixture := map[string]string{"secret": hookKey, "raw": base64.StdEncoding.EncodeToString(body), "id": event.ID, "timestamp": signed.Header.Get("X-Realmctl-Timestamp"),
		"signature": signed.Header.Get("X-Realmctl-Signature"), "reply": integration.Signature(hookKey, "reply."+event.ID+".", []byte(`{"id":"0123456789abcdef","action":"servers","expires_at":"2026-12-19T12:01:00Z"}`))}
	encoded, _ := json.Marshal(fixture)
	for _, command := range [][]string{
		{"python3", "testdata/integrations/sdk.py"},
		{"node", "testdata/integrations/sdk.mts"},
		{"python3", "../../sdk/python/example.py", "--key-file", keyfile, "--ca-file", ca, "--origin", origin, "--snapshot"},
		{"node", "../../sdk/typescript/example.ts", keyfile, origin},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		cmd := exec.CommandContext(ctx, command[0], command[1:]...)
		cmd.Env = append(os.Environ(), "RSDK_SIGNATURE="+string(encoded), "NODE_EXTRA_CA_CERTS="+ca, "PYTHONDONTWRITEBYTECODE=1", "RSDK_CA="+ca, "RSDK_ORIGIN="+origin, "RSDK_CONTROL="+ctl.URL, "RSDK_OWNER="+n.token,
			"RSDK_CLIENT="+oauth.id, "RSDK_SECRET="+oauth.key, "RSDK_REDIRECT="+testRedirect, "RSDK_KEY="+c.key)
		output, err := cmd.CombinedOutput()
		cancel()
		if err != nil {
			msg := string(output)
			for _, key := range []string{n.token, c.key, oauth.key} {
				msg = strings.ReplaceAll(msg, key, "REDACTED")
			}
			t.Fatalf("%s %s %v\n%s", command[0], command[1], err, msg)
		}
		t.Log(command[1], "passed")
	}
	if path := os.Getenv("REALMCTL_TEST_TRACE"); path != "" {
		mu.Lock()
		defer mu.Unlock()
		raw, err := json.Marshal(traces)
		if err != nil || os.WriteFile(path, raw, 0600) != nil {
			t.Fatal("could not save projected trace")
		}
	}
}
