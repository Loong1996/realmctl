package render

import (
	"strings"
	"testing"

	"realmctl/internal/model"
)

func TestTomlPerRuleTransport(t *testing.T) {
	st := model.NewState()
	st.Settings.Nameservers = []string{"1.1.1.1"}
	st.Rules = []model.Rule{
		{Enabled: true, ListenAddr: "0.0.0.0", ListenPort: 443, RemoteHost: "land.example.com", RemotePort: 8443, TCP: true, UDP: false},
		{Enabled: false, ListenAddr: "0.0.0.0", ListenPort: 80, RemoteHost: "10.0.0.2", RemotePort: 80, TCP: true, UDP: true},
		{Enabled: true, ListenAddr: "::", ListenPort: 8443, RemoteHost: "2001:db8::8", RemotePort: 443, TCP: true, UDP: true},
	}
	got := Toml(st, "/tmp/realm.log")
	if strings.Contains(got, ":80") {
		t.Fatalf("disabled rule leaked:\n%s", got)
	}
	if !strings.Contains(got, `listen = "0.0.0.0:443"`) || !strings.Contains(got, `remote = "land.example.com:8443"`) {
		t.Fatalf("missing endpoint:\n%s", got)
	}
	if !strings.Contains(got, "use_udp = false") || !strings.Contains(got, `remote = "[2001:db8::8]:443"`) {
		t.Fatalf("transport or v6:\n%s", got)
	}
	if !strings.Contains(got, `"1.1.1.1:53"`) {
		t.Fatalf("nameserver:\n%s", got)
	}
}
