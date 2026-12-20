package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"realmctl/internal/integration"
)

// Test-only HTTPS receiver. Production dial rules are tested separately.
func withReceiver(n *node, f http.HandlerFunc) {
	n.t.Helper()
	ts := httptest.NewTLSServer(f)
	n.t.Cleanup(ts.Close)
	tr := ts.Client().Transport.(*http.Transport).Clone()
	tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", ts.Listener.Addr().String())
	}
	tr.TLSClientConfig.ServerName = "example.com"
	n.api.portal.client.Transport = tr
	n.t.Cleanup(tr.CloseIdleConnections)
}
func macFor(secret, prefix string, body []byte) string {
	h := hmac.New(sha256.New, []byte(secret))
	fmt.Fprint(h, prefix)
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}
func verifiedBody(t *testing.T, r *http.Request, secret string) []byte {
	t.Helper()
	raw, _ := io.ReadAll(r.Body)
	prefix := r.Header.Get("X-Realmctl-Timestamp") + "." + r.Header.Get("X-Realmctl-Delivery") + "."
	if r.Header.Get("X-Realmctl-Signature") != macFor(secret, prefix, raw) || r.Header.Get("Authorization") != "" || strings.Contains(string(raw), secret) {
		t.Error("bad authentication")
	}
	return raw
}
func TestWebhookDelivery(t *testing.T) {
	n := newNode(t)
	client := newClient(n, fullGrant("local"))
	path := "/api/apps/" + client.id + "/webhook"
	owner(n).request("PUT", path, map[string]any{"url": "https://127.0.0.1", "events": []string{"server.online"}}, "", "", 400)
	row := owner(n).request("PUT", path, map[string]any{"url": "https://example.com/hook", "events": []string{"rules.changed", "alert.raised"}}, "", "", 200)
	secret := formValue(row, "webhook_secret")
	if secret == "" || strings.Contains(owner(n).get("/api/apps", 200).Body.String(), secret) {
		t.Fatal("hook secret exposure")
	}
	n.api.observeHooks(context.Background())
	n.send("POST", "/api/targets", ports(), "", 200)
	n.api.observeHooks(context.Background())
	n.api.observeHooks(context.Background())
	var first integration.Delivery
	changed := 0
	for _, d := range n.api.apps.Read().Deliveries {
		if d.Event.Type == "rules.changed" {
			changed++
			first = d
		}
	}
	if changed != 1 {
		t.Fatalf("expected one distinct change, got %d", changed)
	}
	var calls atomic.Int32
	withReceiver(n, func(w http.ResponseWriter, r *http.Request) {
		raw := verifiedBody(t, r, secret)
		if strings.Contains(string(raw), "10.0.1.10") || r.Header.Get("X-Realmctl-Delivery") != first.Event.ID || r.URL.Path != "/hook" {
			t.Error("unexpected disclosure")
		}
		if calls.Add(1) == 1 {
			http.Redirect(w, r, "https://example.com/other", 307)
			return
		}
		w.WriteHeader(204)
	})
	n.api.deliver(context.Background(), first)
	if calls.Load() != 1 {
		t.Fatal("followed a redirect")
	}
	n.api.apps = integration.Open(n.api.Engine.DataDir)
	var found bool
	for _, d := range n.api.apps.Read().Deliveries {
		if d.Event.ID == first.Event.ID {
			if d.Attempt != 1 || !d.Next.After(d.Event.Time) {
				t.Fatal("lost retry")
			}
			n.api.deliver(context.Background(), d)
			found = true
		}
	}
	if !found || calls.Load() != 2 {
		t.Fatal("retry missing")
	}
	for _, d := range n.api.apps.Read().Deliveries {
		if d.Event.ID == first.Event.ID {
			t.Fatal("delivery not acknowledged")
		}
	}
	owner(n).request("DELETE", path, nil, "", "", 200)
	n.api.deliver(context.Background(), first)
	if calls.Load() != 2 {
		t.Fatal("revoked destination called")
	}
}
func TestConnectorBoundedRequests(t *testing.T) {
	n := newNode(t)
	n.send("POST", "/api/targets", ports(), "", 200)
	rid := n.api.Engine.Store.Snapshot().Rules[0].ID
	c := createClient(n, integration.Registration{Kind: "connector", Relay: "https://example.com/receive", Name: "ops", Expires: time.Now().Add(time.Hour),
		Grants: []integration.Grant{{Server: "local", Scopes: []string{"servers:read", "rules:read", "rules:toggle"}, Write: []string{rid}}}})
	c.get(v1Root+"/servers", 401)
	a := n.api.apps.Read().Apps[c.id]
	var step atomic.Int32
	withReceiver(n, func(w http.ResponseWriter, r *http.Request) {
		raw := verifiedBody(t, r, c.key)
		var poll connectorPoll
		if json.Unmarshal(raw, &poll) != nil || poll.Nonce != r.Header.Get("X-Realmctl-Delivery") || poll.App != c.id {
			t.Error("invalid poll")
		}
		job := connectorRequest{Action: "rule", Server: "local", Rule: rid, ID: integration.Random(12), Expires: time.Now().Add(time.Minute)}
		i := step.Add(1)
		if i == 2 {
			if poll.Reply == nil || poll.Reply.ETag == "" {
				t.Error("no previous response")
				return
			}
			job.Action = "toggle"
			job.Match = poll.Reply.ETag
			job.Body = json.RawMessage(`{"enabled":false}`)
		}
		if i == 3 {
			job.Action = "ssh"
		}
		if i == 4 {
			poll.Nonce = "not-this-poll"
		}
		if i == 5 {
			w.WriteHeader(204)
			return
		}
		data, _ := json.Marshal(job)
		w.Header().Set("X-Realmctl-Signature", macFor(c.key, "reply."+poll.Nonce+".", data))
		w.Write(data)
	})
	var result *integration.RelayReply
	for i, want := range []int{200, 200, 400, 400, 0} {
		prev := result
		next, err := n.api.pollConnector(context.Background(), a, prev)
		result = next
		if i == 3 {
			if err == nil || next != prev {
				t.Fatal("accepted response for another poll")
			}
		} else if err != nil {
			t.Fatal(err)
		}
		if want == 0 {
			if result != nil {
				t.Fatal("expected ACK")
			}
			continue
		}
		if result == nil || result.Status != want || strings.Contains(string(result.Body), "10.0.1.10") {
			t.Fatalf("bad reply #%d", i)
		}
	}
	if n.api.Engine.Store.Snapshot().Rules[0].Enabled {
		t.Fatal("toggle not applied")
	}
	for _, q := range []connectorRequest{{Action: "toggle", Server: "../users", Rule: rid}, {Action: "rules", Server: "https://example.com"}, {Action: "rule", Server: "local", Rule: "../x"}, {Action: "shell"}} {
		if _, _, ok := q.route(); ok {
			t.Fatal("unexpected route")
		}
	}
	owner(n).request("DELETE", "/api/apps/"+c.id, nil, "", "", 200)
	if _, err := n.api.pollConnector(context.Background(), a, nil); err == nil {
		t.Fatal("revoked connector polled")
	}
}

func TestWebhookDropsDequeuedEventOnGrantChange(t *testing.T) {
	n := newNode(t)
	c := newClient(n, fullGrant("local"))
	path := "/api/apps/" + c.id
	owner(n).request("PUT", path+"/webhook", map[string]any{"url": "https://example.com/hook", "events": []string{"rules.changed"}}, "", "", 200)
	n.api.observeHooks(context.Background())
	n.send("POST", "/api/targets", ports(), "", 200)
	n.api.observeHooks(context.Background())
	jobs := n.api.apps.Read().Deliveries
	if len(jobs) != 1 {
		t.Fatal("expected a queued event")
	}
	a := n.api.apps.Read().Apps[c.id].Registration
	a.Grants = []integration.Grant{{Server: "local", Scopes: []string{"servers:read"}}}
	owner(n).request("PUT", path, a, "", "", 200)
	var calls atomic.Int32
	withReceiver(n, func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(204) })
	n.api.deliver(context.Background(), jobs[0])
	if calls.Load() != 0 {
		t.Fatal("delivered an old event after a grant change")
	}
}

func TestEventPollingHasScopedDeviceChangesWithoutWebhook(t *testing.T) {
	n := newNode(t)
	client := newClient(n, fullGrant("local"))
	hidden := newClient(n, integration.Grant{Server: "local", Scopes: []string{"servers:read", "events:read"}})
	n.api.observeHooks(context.Background())
	if len(n.api.apps.Read().Observed) != 0 {
		t.Fatal("idle accounts caused a device poll")
	}
	for _, a := range []apiClient{client, hidden} {
		a.get(v1Root+"/events?limit=10", 200)
	}
	n.api.observeHooks(context.Background())
	n.send("POST", "/api/targets", ports(), "", 200)
	n.api.observeHooks(context.Background())
	if len(n.api.apps.Read().Deliveries) != 0 {
		t.Fatal("unexpected webhook enqueue")
	}
	path := v1Root + "/events?since=2020-01-01T00%3A00%3A00Z"
	if !strings.Contains(client.get(path, 200).Body.String(), "rules.changed") {
		t.Fatal("no device delta")
	}
	if strings.Contains(hidden.get(path, 200).Body.String(), "rules.changed") {
		t.Fatal("hidden rule change")
	}
	app := n.api.apps.Read().Apps[client.id]
	if n.api.feed.watching(app, time.Now().Add(91*time.Second)) {
		t.Fatal("polling not released")
	}
}
