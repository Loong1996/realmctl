package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"realmctl/internal/model"
	"realmctl/internal/ops"
)

func TestExplicitDNSPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Update(func(s *model.State) error {
		_, err := ops.UpdateSettings(s, ops.SettingsIn{Nameservers: []string{"1.1.1.1", "8.8.8.8"}})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.1.1.1:53", "8.8.8.8:53"}
	for _, instance := range []*Store{st, again} {
		if got := instance.Snapshot().Settings.Nameservers; !reflect.DeepEqual(got, want) {
			t.Fatalf("nameservers = %v, want %v", got, want)
		}
	}
}

func TestLegacyAddressesOnReload(t *testing.T) {
	for _, tc := range []struct {
		name, other, want string
	}{
		{"unanimous", "edge.example.com", "edge.example.com"},
		{"different", "alt.example.com", ""},
		{"partially configured", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			st := model.NewState()
			st.Rules = []model.Rule{{RemoteHost: "one", ListenPort: 9011}, {RemoteHost: "two", ListenPort: 9012}}
			st.Targets = map[string]model.Target{
				"one": {Name: "NAS", EntryHost: "edge.example.com"},
				"two": {EntryHost: tc.other},
			}
			raw, err := json.Marshal(st)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "state.json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			read := func() *Store {
				s, err := Open(dir)
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			s := read()
			got := s.Snapshot()
			if got.Settings.EntryHost != tc.want || got.Targets["one"].Name != "NAS" {
				t.Fatal(got.Targets)
			}
			if tc.want == "" {
				if got.Targets["one"].EntryHost != "edge.example.com" || got.Targets["two"].EntryHost != tc.other {
					t.Fatal("conflicting addresses lost")
				}
			} else if len(got.Targets) != 1 || got.Targets["one"].EntryHost != "" {
				t.Fatal("legacy metadata retained")
			}
			for _, host := range []string{"", "gateway.example.com", ""} {
				if err := s.Update(func(next *model.State) error {
					_, err := ops.UpdateSettings(next, ops.SettingsIn{EntryHost: &host})
					return err
				}); err != nil {
					t.Fatal(err)
				}
				s = read()
				updated := s.Snapshot()
				if updated.Settings.EntryHost != host || updated.Targets["one"].Name != "NAS" || updated.Targets["one"].EntryHost != "" || updated.Targets["two"].EntryHost != "" || !reflect.DeepEqual(updated.Rules, st.Rules) {
					t.Fatal("stale address returned on reload or rules changed")
				}
			}
		})
	}
}

func TestBoundedHistoryDoesNotRecordRuntimeOrSecrets(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < limitHistory+3; i++ {
		if err = s.Update(func(st *model.State) error { st.Settings.TCPTimeout++; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Update(func(st *model.State) error {
		st.LastResolve = "now"
		st.Settings.Token = model.NewToken()
		model.AddEvent(st, "info", "ok")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st := s.Snapshot()
	fs, err := os.ReadDir(filepath.Join(s.Dir(), "history"))
	if err != nil || len(st.History) != limitHistory || len(fs) != limitHistory {
		t.Fatal(err, len(fs))
	}
	record, err := ReadArchive(s.Dir(), st, st.History[len(st.History)-1].ID)
	if err != nil || record.Document.Settings.TCPTimeout != st.Settings.TCPTimeout-1 {
		t.Fatal(err, record)
	}
}
