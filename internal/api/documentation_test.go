package api

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/workflow"
)

// The handoff must be executable with real IDs. Two front doors share one
// real mTLS peer in an isolated fixture and no real sockets are forwarded.
func TestHandoffExample(t *testing.T) {
	raw, err := os.ReadFile("../../docs/xboard-integration.md")
	if err != nil {
		t.Fatal(err)
	}
	l := newLab(t, "request")
	remap := strings.NewReplacer(strings.Repeat("a", 64), "local", strings.Repeat("b", 64), l.edgeID, strings.Repeat("c", 64), l.relayID)
	var grants []integration.Grant
	var intent workflow.Intent
	var readOnly integration.Grant
	for _, block := range strings.Split(string(raw), "```json\n")[1:] {
		sample, _, ok := strings.Cut(block, "\n```")
		if !ok || !json.Valid([]byte(sample)) {
			t.Fatal("invalid handoff JSON")
		}
		value := []byte(remap.Replace(sample))
		switch {
		case strings.HasPrefix(sample, "["):
			err = strictJSON(value, &grants)
		case strings.Contains(sample, `"paths":[`):
			err = strictJSON(value, &intent)
		case strings.Contains(sample, `"mode":"read"`):
			err = strictJSON(value, &readOnly)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(grants) != 2 || len(intent.Paths) != 2 || readOnly.Mode != "read" {
		t.Fatal("examples missing")
	}
	for id, host := range map[string]string{"local": "a.example.org", l.edgeID: "b.example.org"} {
		p := inventory(host)
		p.Group = "fronts"
		p.Next = []string{l.relayID}
		p.Targets = nil
		if id == "local" {
			p.Addresses[0].Mapping = []workflow.Mapping{{Listen: 20001, Port: 41001}}
		}
		appProfile(t, l.hub, id, p)
	}
	ix := l.hub.api.flows.Read().Profiles[l.relayID]
	ix.Addresses = []workflow.Address{{Kind: "private", Host: "10.22.0.10", ID: "inside"}}
	appProfile(t, l.hub, l.relayID, ix)
	c := createClient(l.hub, integration.Registration{Name: "test", Tenant: "tenant-a", Expires: time.Now().Add(time.Hour), Grants: grants})
	preview := planned(t, c, "changes", intent, 200)
	if !preview.Approval || preview.Actions != 3 || preview.Count != 2 {
		t.Fatal(preview)
	}
	submitTicket(t, c, "changes", intent, preview, integration.Random(16), 403)
	job := submitTicket(t, c, "proposals", intent, preview, integration.Random(16), 202)
	owner(l.hub).request("POST", "/api/work/review", review(c, job), "", "", 200)
	out := execute(t, l.hub, job.ID, "start", "success")
	book := l.hub.api.flows.Read()
	first, second := book.Paths[out.Paths[0]], book.Paths[out.Paths[1]]
	if first.ClientPort != 41001 || second.ClientPort != 20001 || first.Hops[1].Rule != second.Hops[1].Rule || first.Hops[0].Host != "10.22.0.10" {
		t.Fatal("documented sharing or NAT projection failed")
	}
	readerGrants := []integration.Grant{}
	for _, h := range first.Hops {
		g := readOnly
		g.Server = h.Server
		g.Paths = []string{first.ID}
		readerGrants = append(readerGrants, g)
	}
	reader := createClient(l.hub, integration.Registration{Name: "points", Tenant: "tenant-a", Expires: time.Now().Add(time.Hour), Grants: readerGrants})
	data := reader.get(v1Root+"/paths/"+first.ID, 200).Body.String()
	for _, s := range []string{"10.22.0.10", "192.0.2.6", "client_host", "external_id", "listen_addr", "rule_id", "tenant-a"} {
		if strings.Contains(data, s) {
			t.Fatal("read grant returned", s)
		}
	}
	reader.get(v1Root+"/paths/"+second.ID, 404)
	reader.get(v1Root+"/paths/"+first.ID+"/health", 200)
	planned(t, reader, "changes", intent, 403)
}
