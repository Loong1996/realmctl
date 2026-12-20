package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"realmctl/internal/model"
)

func TestRedactedOfflineStatus(t *testing.T) {
	st := model.NewState()
	st.Operators = []model.Operator{{Hash: "account-hash"}}
	st.Servers = []model.LinkedServer{{SSH: "user@private", SSHSession: true, Certificate: []byte("example")}}
	st.Callbacks = st.Servers
	raw, err := json.Marshal(redactStatus(st))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"account-hash", "user@private", "ssh_session", "ZXhhbXBsZQ==", st.Settings.Token} {
		if bytes.Contains(raw, []byte(name)) {
			t.Fatal("credential metadata in status")
		}
	}
	if st.Servers[0].SSH == "" {
		t.Fatal("redaction altered source state")
	}
}
