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
}
