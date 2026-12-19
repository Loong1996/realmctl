package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"realmctl/internal/model"
	"realmctl/internal/ops"
)

func TestVisibleFleetAndStream(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	c.start()
	ab := a.pair(b.issue("manage"), "B")
	a.pair(c.issue("read"), "C")
	id := strings.TrimPrefix(ab, "/api/peers/servers/")
	a.send("PUT", ab+"/group", map[string]string{"group": "lab"}, "", 200)
	a.send("POST", ab+"/targets", ports(), "", 200)
	var f frame
	raw := a.send("GET", "/api/fleet", nil, "", 200)
	a.getResult(raw, &f)
	if len(f.Servers) != 3 || f.Servers[1].Group != "lab" || len(f.Servers[1].Rules) != 2 || f.Servers[2].Role != "read" || bytes.Contains(raw, []byte(b.token)) {
		t.Fatal("fleet mismatch")
	}
	var issued struct{ Key string }
	a.getResult(a.send("POST", "/api/users", map[string]any{"name": "observer", "role": "read", "servers": []string{id}}, "", 200), &issued)
	svc := httptest.NewServer(a.handler)
	defer svc.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", svc.URL+"/api/live", nil)
	req.Header.Set("Authorization", "Bearer "+issued.Key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if !strings.Contains(res.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatal(res.Status)
	}
	line, err := bufio.NewReader(res.Body).ReadString('\n')
	if err != nil || json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &f) != nil || len(f.Servers) != 1 || f.Servers[0].ID != id || f.Servers[0].Role != "read" {
		t.Fatal(err, line)
	}
	cancel()
	res.Body.Close()
	b.api.Peers.Close()
	a.getResult(a.send("GET", "/api/fleet?refresh=1", nil, "", 200), &f)
	if f.Servers[1].Online || len(f.Servers[1].Rules) > 0 || len(f.Alerts) == 0 {
		t.Fatal("offline or stale state")
	}
	for _, alert := range f.Alerts {
		if alert.Server == id {
			return
		}
	}
	t.Fatal("missing alert")
}

func TestChecksRequireSavedEnabledRule(t *testing.T) {
	n := newNode(t)
	n.send("POST", "/api/check", map[string]string{"host": "other"}, "", 400)
	target, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	_, p, _ := net.SplitHostPort(target.Addr().String())
	port, _ := strconv.Atoi(p)
	var rule model.Rule
	n.getResult(n.send("POST", "/api/rules", map[string]any{"listen_addr": "0.0.0.0", "listen_port": 8345, "remote_host": "127.0.0.1", "remote_port": port, "tcp": true}, "", 200), &rule)
	body := map[string]string{"id": rule.ID}
	n.send("POST", "/api/check", body, "stale", 412)
	raw := n.send("POST", "/api/check", body, ops.RuleRevision(rule), 200)
	if !strings.Contains(string(raw), `"status":"ok"`) {
		t.Fatal(string(raw))
	}
	rule.Enabled = false
	n.send("PATCH", "/api/rules/"+rule.ID, map[string]bool{"enabled": false}, "", 200)
	n.send("POST", "/api/check", body, ops.RuleRevision(rule), 400)
}
func TestAlertChangesAndRetention(t *testing.T) {
	dir := t.TempDir()
	book := newBook(dir)
	admin := account{model.Operator{Role: "admin"}}
	sample := []fleetNode{{ID: "one", Name: "office", Error: "timeout"}}
	book.observe(sample)
	book.observe(sample)
	if len(book.list(admin)) != 1 {
		t.Fatal("duplicate alert")
	}
	sample[0].Online = true
	book.observe(sample)
	if got := newBook(dir).list(admin); len(got) != 2 || got[0].Level != "info" {
		t.Fatal(got)
	}
	if len(book.list(account{model.Operator{Role: "read", Servers: []string{"two"}}})) != 0 {
		t.Fatal("alert disclosed outside scope")
	}
}
