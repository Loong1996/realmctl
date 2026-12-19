package model

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestOldRoleFieldIsDropped(t *testing.T) {
	raw := []byte(`{"version":1,"settings":{"role":"front","api_listen":"0.0.0.0:8686","token":"abcdefgh"},"rules":[],"allows":[],"events":[]}`)
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	Normalize(&st)
	out, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte(`"role"`)) {
		t.Fatalf("role still stored: %s", out)
	}
	if st.Settings.APIListen != "0.0.0.0:8686" || st.Settings.Token != "abcdefgh" {
		t.Fatalf("settings changed: %+v", st.Settings)
	}
	def := DefaultSettings().Nameservers
	if len(st.Settings.Nameservers) != len(def) || st.Settings.Nameservers[0] != def[0] || st.Settings.Nameservers[1] != def[1] {
		t.Fatalf("nameservers = %v", st.Settings.Nameservers)
	}
}

func TestLegacyPublicDNSIsReplaced(t *testing.T) {
	st := NewState()
	st.Settings.Nameservers = []string{"1.1.1.1:53", "8.8.8.8:53"}
	Normalize(&st)
	def := DefaultSettings().Nameservers
	if st.Settings.Nameservers[0] != def[0] || st.Settings.Nameservers[1] != def[1] {
		t.Fatalf("legacy nameservers kept: %v", st.Settings.Nameservers)
	}

	st.Settings.Nameservers = []string{"183.60.83.19"}
	Normalize(&st)
	if len(st.Settings.Nameservers) != 1 || st.Settings.Nameservers[0] != "183.60.83.19" {
		t.Fatalf("custom nameserver replaced: %v", st.Settings.Nameservers)
	}
}

func TestCustomDNSPortsAreNotLegacyDefaults(t *testing.T) {
	st := NewState()
	st.Settings.Nameservers = []string{"1.1.1.1:5353", "8.8.8.8:53"}
	Normalize(&st)
	if got := st.Settings.Nameservers[0]; got != "1.1.1.1:5353" {
		t.Fatal(got)
	}
}

func TestFreshPanelUsesLoopbackPreservesExistingListen(t *testing.T) {
	st := NewState()
	if st.Settings.APIListen != "127.0.0.1:8686" {
		t.Fatal(st.Settings.APIListen)
	}
	st.Settings.APIListen = "10.2.3.4:7777"
	Normalize(&st)
	if st.Settings.APIListen != "10.2.3.4:7777" {
		t.Fatal("changed existing address")
	}
}
