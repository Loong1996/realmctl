package daemon

import (
	"net"
	"net/http/httptest"
	"testing"

	"realmctl/internal/api"
	"realmctl/internal/engine"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/store"
)

func TestDedicatedListener(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	service := api.New(engine.New(dir, dir, st, nil, nil))
	if srv, ln, err := publicListener(st, service, APIOptions{}); err != nil || srv != nil || ln != nil {
		t.Fatal("listener automatically started")
	}
	for _, tc := range []APIOptions{{Listen: "0.0.0.0:8443", Origin: "https://example.org"}, {Listen: "127.0.0.1:8687", Origin: "https://example.org"}, {Listen: "127.0.0.1:8443", Origin: "http://example.org"}} {
		if _, ln, err := publicListener(st, service, tc); err == nil {
			if ln != nil {
				ln.Close()
			}
			t.Fatal("unsafe listener")
		}
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()
	srv, ln, err := publicListener(st, service, APIOptions{Listen: addr, Origin: "https://api.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	for path, status := range map[string]int{"/api/apps": 404, "/": 404, "/api/session": 404, "/api/peers": 404, "/api/v1/servers": 401, "/api/v1/../apps": 401, "/.well-known/oauth-authorization-server": 200} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+st.Snapshot().Settings.Token)
		r := httptest.NewRecorder()
		srv.Handler.ServeHTTP(r, req)
		if r.Code != status {
			t.Fatalf("%s returned %d", path, r.Code)
		}
	}
	port := ln.Addr().(*net.TCPAddr).Port
	if err := st.Update(func(x *model.State) error {
		if x.IntegrationPort != port {
			t.Fatal("lost listener reservation")
		}
		_, err := ops.AddRule(x, ops.RuleIn{ListenPort: port, ListenAddr: "127.0.0.1", RemoteHost: "192.0.2.5", RemotePort: 444})
		return err
	}); err == nil {
		t.Fatal("accepted conflicting rule")
	}
}
