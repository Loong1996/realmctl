package store

import (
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
