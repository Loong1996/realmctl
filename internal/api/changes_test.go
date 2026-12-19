package api

import (
	"bytes"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"testing"
)

func TestPreviewBatchRestoreAndTransfer(t *testing.T) {
	a, b, c := newNode(t), newNode(t), newNode(t)
	b.start()
	c.start()
	from := a.pair(b.issue("manage"), "source")
	to := a.pair(c.issue("manage"), "destination")
	a.send("POST", from+"/allows", map[string]any{"value": "192.0.2.8", "kind": "ip"}, "", 200)
	a.send("POST", from+"/targets", ports(), "", 200)
	cfg := func(path string) struct {
		Revision string
		Document model.Config
	} {
		var res struct {
			Revision string
			Document model.Config
		}
		raw := a.send("GET", path+"/config", nil, "", 200)
		for _, hidden := range []string{a.token, b.token, c.token, `"token"`, `"certificate"`, `"realm_bin"`, `"servers"`, `"controllers"`, `"users"`, `"ssh"`} {
			if bytes.Contains(raw, []byte(hidden)) {
				t.Fatal("private data in backup")
			}
		}
		a.getResult(raw, &res)
		return res
	}
	source := cfg(from)
	a.send("POST", to+"/allows", map[string]any{"value": "203.0.113.15", "kind": "ip"}, "", 200)
	original := cfg(to)
	in := ops.Batch{Action: "copy", Document: &source.Document, Preview: true}
	for _, r := range source.Document.Rules {
		in.IDs = append(in.IDs, r.ID)
	}
	var preview changeset
	a.getResult(a.send("POST", to+"/changes", in, original.Revision, 200), &preview)
	if preview.Applied || len(preview.Changes) < 3 || cfg(to).Revision != original.Revision {
		t.Fatal(preview)
	}
	in.Preview = false
	a.send("POST", to+"/changes", in, original.Revision, 200)
	changed := cfg(to)
	if len(changed.Document.Rules) != 2 || len(changed.Document.Allows) != 2 || !changed.Document.Allows[1].Scoped {
		t.Fatal(changed.Document)
	}
	for _, r := range changed.Document.Rules {
		if r.Policy != "selected" || len(r.SourceIDs) != 1 || r.SourceIDs[0] != changed.Document.Allows[1].ID {
			t.Fatal("copy inherited unrelated sources", r)
		}
	}
	a.send("POST", to+"/changes", in, original.Revision, 412)
	a.send("POST", to+"/changes", in, changed.Revision, 400)
	a.send("POST", to+"/changes", ops.Batch{Action: "delete", IDs: []string{changed.Document.Rules[0].ID, "missing"}}, changed.Revision, 412)
	if cfg(to).Revision != changed.Revision {
		t.Fatal("partial write")
	}
	var hist struct{ History []model.VersionRecord }
	a.getResult(a.send("GET", to+"/history", nil, "", 200), &hist)
	recent := hist.History[0]
	if recent.Action != "接收转发规则" || recent.By == "本机管理员" {
		t.Fatal(recent)
	}
	var detail model.Archive
	a.getResult(a.send("GET", to+"/history/"+recent.ID, nil, "", 200), &detail)
	if len(detail.Document.Rules) != 0 || len(detail.Changes) != recent.Count {
		t.Fatal(detail)
	}
	a.send("POST", to+"/changes", ops.Batch{Action: "restore", HistoryID: recent.ID}, changed.Revision, 200)
	restored := cfg(to)
	if len(restored.Document.Rules) != 0 || len(restored.Document.Allows) != 1 {
		t.Fatal(restored.Document)
	}
	a.send("POST", to+"/changes", ops.Batch{Action: "import", Document: &changed.Document}, restored.Revision, 200)
	if len(cfg(to).Document.Rules) != 2 || len(cfg(from).Document.Rules) != 2 || c.api.Engine.Store.Snapshot().Settings.Token != c.token {
		t.Fatal("import lost data")
	}
	a.send("POST", from+"/changes", ops.Batch{Action: "retarget", IDs: in.IDs, Host: "office.example.net"}, source.Revision, 200)
	for _, r := range cfg(from).Document.Rules {
		if r.RemoteHost != "office.example.net" {
			t.Fatal(r)
		}
	}
}

func TestRejectForeignStateAndSnapshots(t *testing.T) {
	a := newNode(t)
	st := a.api.Engine.Store.Snapshot()
	a.send("POST", "/api/changes", map[string]any{"action": "import", "document": st}, ops.ConfigRevision(st), 400)
	a.send("GET", "/api/history/not-an-id", nil, "", 404)
	if len(a.api.Engine.Store.Snapshot().History) != 0 {
		t.Fatal("recorded failed request")
	}
}
