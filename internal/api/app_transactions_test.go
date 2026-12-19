package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/store"
)

func sampleEdit(port int) *ops.ExternalRule {
	yes, no := true, false
	return &ops.ExternalRule{Name: "网站", ListenAddr: "127.0.0.1", ListenPort: port, RemoteHost: "192.0.2.6", RemotePort: 443, TCP: &yes, UDP: &no, Enabled: &no}
}
func TestAppTargetTransaction(t *testing.T) {
	n := newNode(t)
	ctx := context.Background()
	s := n.api
	if err := s.Engine.Store.Update(func(st *model.State) error {
		st.Allows = []model.Allow{{ID: "source", Enabled: true, Scoped: true, Kind: "ip", Value: "192.0.2.2"}}
		for i, id := range []string{"a", "b"} {
			st.Rules = append(st.Rules, model.Rule{ID: id, Name: "旧服务", ListenPort: 8111 + i, ListenAddr: "127.0.0.1", RemoteHost: "192.0.2.1", RemotePort: 80, TCP: true, Policy: "selected", SourceIDs: []string{"source"}, Remark: "private"})
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rev := ops.ConfigRevision(s.Engine.Store.Snapshot())
	tx := ruleTransaction{ID: integration.Random(16), Batch: ops.RuleEdits{Changes: []ops.RuleEdit{
		{Action: "update", ID: "a", Rule: sampleEdit(8112)}, {Action: "update", ID: "b", Rule: sampleEdit(8111)}, {Action: "create", Rule: sampleEdit(8112)},
	}}}
	run := func(want int) model.RuleReceipt {
		t.Helper()
		out, code := s.commitRules(ctx, tx, rev, model.Change{By: "app"})
		if code != want {
			t.Fatalf("want %d, got %d", want, code)
		}
		return out
	}
	run(400)
	if ops.ConfigRevision(s.Engine.Store.Snapshot()) != rev {
		t.Fatal("partial commit")
	}
	tx.Batch.Changes[2].Rule.ListenPort = 8113
	tx.Preview = true
	if run(200).Count != 3 || ops.ConfigRevision(s.Engine.Store.Snapshot()) != rev {
		t.Fatal("preview mutated state")
	}
	tx.Preview = false
	first := run(200)
	if first.Count != 3 || first.Status != "applied" {
		t.Fatal(first)
	}
	syncs := n.syncs.Load()
	if run(200).Rules[2] != first.Rules[2] || n.syncs.Load() != syncs {
		t.Fatal("repeated execution")
	}
	tx.Batch.Changes[2].Rule.Name = "other"
	run(412)
	tx.ID = integration.Random(16)
	run(412)
	reloaded, err := store.Open(s.Engine.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	st := reloaded.Snapshot()
	r := st.Rules[0]
	if len(st.Rules) != 3 || r.ListenPort != 8112 || r.Policy != "selected" || r.Remark != "private" || len(r.SourceIDs) != 1 || r.SourceIDs[0] != "source" {
		t.Fatal("policy changed", r)
	}
	if rec, ok := receiptOf(st, first.ID, "local"); !ok || rec.Status != "applied" || rec.Revision != ops.ConfigRevision(st) {
		t.Fatal("missing durable receipt")
	}
	if _, ok := receiptOf(st, first.ID, "other"); ok {
		t.Fatal("other caller read receipt")
	}
	raw, _ := json.Marshal(model.Export(st))
	if strings.Contains(string(raw), first.ID) {
		t.Fatal("private entry exported")
	}
	st.APIReceipts = nil
	if ops.ConfigRevision(st) != first.Revision {
		t.Fatal("receipt changed validator")
	}
}
