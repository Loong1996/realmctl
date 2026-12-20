package engine

import (
	"runtime"
	"testing"

	"realmctl/internal/model"
)

func TestUnitSignaturesIgnoreOrderMetadataAndUnrelatedProtocols(t *testing.T) {
	r := model.Rule{ID: "a", Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 7000, RemoteHost: "192.0.2.10", RemotePort: 80, TCP: true}
	u := r
	u.ID, u.ListenPort, u.UDP = "b", 7001, true
	st := model.State{Settings: model.DefaultSettings(), Rules: []model.Rule{r, u}}
	original := portUnits(st, "/realm")
	r.Name, r.Remark, r.Policy = "backend", "edited", "all"
	u.UDP, u.RemotePort = false, 81
	st.Rules = []model.Rule{u, r, {ListenPort: 7002}}
	next := portUnits(st, "/realm")
	if len(next) != 2 || original[0] != next[1] || original[1].Signature == next[0].Signature {
		t.Fatal(next)
	}
	if portUnits(st, "/other")[1].Signature == original[0].Signature {
		t.Fatal("ignored changed executable")
	}
	st.Settings.UDPTimeout++
	if portUnits(st, "/realm")[1].Signature == original[0].Signature {
		t.Fatal("ignored global config")
	}
}
func TestReloadModes(t *testing.T) {
	var e Engine
	st := model.State{Settings: model.DefaultSettings()}
	for i := 0; i < autoPortLimit; i++ {
		st.Rules = append(st.Rules, model.Rule{Enabled: true, ListenPort: 10000 + i})
	}
	check := func(want string) {
		t.Helper()
		if runtime.GOOS != "linux" {
			want = "single"
		}
		if got := e.reloadMode(st); got != want {
			t.Fatalf("got %s, expected %s", got, want)
		}
	}
	check("ports")
	st.Rules = append(st.Rules, model.Rule{ListenPort: 8000})
	check("ports")
	st.Rules[len(st.Rules)-1].Enabled = true
	check("single")
	st.Rules = st.Rules[:1]
	check("single")
	st.Rules = nil
	check("ports")
	st.Settings.ReloadMode = "single"
	check("single")
	st.Settings.ReloadMode = "ports"
	check("ports")
}
