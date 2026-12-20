package console

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"realmctl/internal/model"
)

func TestWebConfigAndControlPortReservations(t *testing.T) {
	base := model.NewState()
	base.IntegrationPort = 9443
	base.Settings.PeerListen = "127.0.0.1:8688"
	base.Rules = []model.Rule{{ListenPort: 4100, Enabled: true}}
	for _, opts := range []Web{
		{Listen: "0.0.0.0:8686"}, {Listen: "[::]:8686"}, {Listen: "127.0.0.1:22"},
		{Listen: "127.0.0.1:8687"}, {Listen: "127.0.0.1:8688"}, {Listen: "127.0.0.1:9443"}, {Listen: "127.0.0.1:4100"},
		{Listen: "127.0.0.1:8686", Cert: "root.pem"}, {Listen: "127.0.0.1:8686", HTTPS: true, Name: "https://web.example.org"},
		{Listen: "127.0.0.1:8686", HTTPS: true, Cert: "relative", Key: "relative"}, {Listen: "127.0.0.1:8686", HTTPS: true, Name: "two.example.org", Cert: "/fake"},
	} {
		st := base
		if err := opts.Apply(&st); err == nil {
			t.Fatalf("invalid web config accepted %+v", opts)
		}
	}
	for _, opts := range []Web{
		{Listen: "[::1]:9866"}, {Listen: "192.0.2.7:8686", HTTPS: true, Name: "panel.example.org"}, {Listen: "127.0.0.1:8686"},
	} {
		if err := opts.Apply(&base); err != nil || PanelConfig(base) != opts {
			t.Fatalf("unequal web config %+v, %v", PanelConfig(base), err)
		}
	}
}

func TestDedicatedListenerCompatibility(t *testing.T) {
	dir := t.TempDir()
	active := filepath.Join(dir, activeAPI)
	if v, e := ReadListener(dir); e != nil || !v.Off() {
		t.Fatal("initial listener must be off", e)
	}
	if e := os.WriteFile(active, []byte(`{"origin":"https://app.example.org","listen":"127.0.0.1:8443","cert":"","key":""}`), 0600); e != nil {
		t.Fatal(e)
	}
	l, e := ReadListener(dir)
	if e != nil || l.Off() || l.Listen != "127.0.0.1:8443" {
		t.Fatal("legacy config", l, e)
	}
	for _, v := range []string{"https://app.example.org/a", "https://app.example.org?foo", "https://user@app.example.org", "http://localhost:8443", "https://app.example.org:65536", "https://app.example.org:0"} {
		if _, err := Origin(v); err == nil {
			t.Fatal("invalid origin", v)
		}
	}
	for _, paused := range []bool{true, false, true} {
		l.Disabled = paused
		if e = SaveListener(dir, l); e != nil {
			t.Fatal(e)
		}
		if got, err := ReadListener(dir); err != nil || got != l {
			t.Fatalf("roundtrip %v, %v", got, err)
		}
		file := active
		if paused {
			file = filepath.Join(dir, pausedAPI)
		}
		if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0600 {
			t.Fatal("file permissions", err)
		}
	}
	if e = os.Symlink(filepath.Join(dir, pausedAPI), active); e != nil {
		t.Fatal(e)
	}
	if _, e = ReadListener(dir); e == nil {
		t.Fatal("unexpected symlink")
	}
}

func TestAccountChangesAreBoundToCurrentGeneration(t *testing.T) {
	dir := t.TempDir()
	pw := "  " + strings.Repeat("字", 12) + "  "
	for _, name := range []string{"", "space name", "bad/owner", strings.Repeat("x", 49)} {
		if _, err := ChangeOwner(dir, name, pw, "", false); err == nil {
			t.Fatal("invalid account accepted")
		}
	}
	for _, pass := range []string{"", "only-short", strings.Repeat(" ", 20), strings.Repeat("x", 1025), pw + "\n"} {
		if _, err := ChangeOwner(dir, "admin", pass, "", false); err == nil {
			t.Fatal("invalid password accepted")
		}
	}
	v, e := ChangeOwner(dir, "维护者", pw, "", false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ChangeOwner(dir, "", "", "", true); !errors.Is(e, ErrChanged) {
		t.Fatal("lost change", e)
	}
	if current, ok, e := Authenticate(dir, "维护者", pw); !ok || e != nil || v != current {
		t.Fatal("invalid credentials", e)
	}
	next, e := ChangeOwner(dir, "", "", v.Revision, true)
	if e != nil || next.Enabled || next.Revision == v.Revision {
		t.Fatal("revocation", e)
	}
	if _, ok, e := Authenticate(dir, "维护者", pw); ok || e != nil {
		t.Fatal("disabled credentials usable", e)
	}
}
