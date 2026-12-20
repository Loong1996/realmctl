package api

import (
	"strings"
	"testing"

	"realmctl/internal/integration"
	"realmctl/internal/ops"
)

func TestDirectReceiptReviewPreservesEvidenceAfterRevocation(t *testing.T) {
	for _, verify := range []bool{true, false} {
		n := newNode(t)
		app := newClient(n, fullGrant("local"))
		direct := v1Root + "/servers/local/rules"
		rule := sampleEdit(21009)
		response := app.request("POST", direct, rule, app.get(direct, 200).Header().Get("ETag"), integration.Random(16), 200)
		var receipt integration.Receipt
		n.getResult(response.Body.Bytes(), &receipt)
		// Reproduce interruption after the target committed the rule. Only
		// the local integration registry is changed, never target state.
		err := n.api.apps.Update(func(st *integration.State) error {
			r := st.Operations[receipt.ID]
			r.Edits = []ops.RuleEdit{{Action: "create", Rule: rule}}
			r.Status, r.Problem, r.Response = "outcome_unknown", "outcome_unknown", 502
			if !verify {
				r.RequestHash = integration.Random(32)
			}
			st.Operations[receipt.ID] = r
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		root := "/api/work/receipts"
		app.get(root, 401)
		app.get(v1Root+"/work/receipts", 404)
		owner(n).request("DELETE", "/api/apps/"+app.id, nil, "", "", 200)
		app.get(direct, 401)
		var listing struct{ Items []openReceipt }
		view := owner(n).get(root, 200)
		n.getResult(view.Body.Bytes(), &listing)
		if len(listing.Items) != 1 || strings.Contains(view.Body.String(), rule.RemoteHost) {
			t.Fatal("bad recovery projection")
		}
		url := root + "/" + receipt.ID
		tag := `"` + listing.Items[0].RevisionTag + `"`
		code := 200
		if !verify {
			code = 409
		}
		count := n.syncs.Load()
		owner(n).request("POST", url, map[string]any{"action": "verify", "confirm": true}, tag, "", code)
		if !verify {
			owner(n).request("POST", url, map[string]any{"action": "archive", "confirm": true}, tag, "", 400)
			owner(n).request("POST", url, map[string]any{"action": "archive", "confirm": true, "reason": "reviewed"}, tag, "", 200)
		}
		if n.syncs.Load() != count || len(n.api.Engine.Store.Snapshot().Rules) != 1 {
			t.Fatal("review repeated a write")
		}
		if !strings.Contains(owner(n).get(root, 200).Body.String(), `"total":0`) {
			t.Fatal("unresolved")
		}
	}
}
