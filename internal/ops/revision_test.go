package ops

import (
	"testing"

	"realmctl/internal/model"
)

func TestResolverAndLogDoNotInvalidateConfiguration(t *testing.T) {
	st := model.NewState()
	st.Allows = []model.Allow{{ID: "one", Kind: "domain", Value: "home.example.com", Enabled: true}}
	old, allow := ConfigRevision(st), AllowRevision(st.Allows[0])
	model.AddEvent(&st, "info", "解析完成")
	st.Allows[0].Resolved = []string{"192.0.2.2"}
	st.Allows[0].ResolvedAt = "2026-12-19T01:00:00Z"
	st.Allows[0].ResolveError = "暂时无法刷新"
	st.LastResolve = st.Allows[0].ResolvedAt
	if ConfigRevision(st) != old || AllowRevision(st.Allows[0]) != allow || len(st.Allows[0].Resolved) != 1 {
		t.Fatal("versioning modified resolver state or included runtime fields")
	}
	st.Allows[0].Enabled = false
	if ConfigRevision(st) == old || AllowRevision(st.Allows[0]) == allow {
		t.Fatal("did not detect disabled source")
	}
}
