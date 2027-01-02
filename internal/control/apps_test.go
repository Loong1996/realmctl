package control

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
)

func TestAppModes(t *testing.T) {
	opts := Options{Version: "dev", DataDir: t.TempDir(), Password: "testing-credential-2026", Profile: "light"}
	s, err := Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	browser := testConsole(t, s)
	admin := browser.login(t)
	api := func(id, action string, rev, want int) {
		t.Helper()
		admin.call(t, "POST /apps", fmt.Sprintf(`{"id":%q,"action":%q,"revision":%d}`, id, action, rev), want)
	}
	browser.call(t, "GET /apps", "", 401)
	admin.call(t, "GET /plugins", "", 200)
	admin.call(t, "GET /commerce/state", "", 404)
	admin.call(t, "GET /payments", "", 404)
	admin.call(t, "GET /observe/tests", "", 404)
	admin.call(t, "GET /public/status", "", 404)
	admin.call(t, "GET /portal/options", "", 404)
	raw, _ := admin.call(t, "GET /state", "", 200)
	var o struct {
		Disabled []string `json:"disabled_pages"`
	}
	if json.Unmarshal(raw, &o) != nil || len(o.Disabled) < 5 {
		t.Fatal("missing disabled pages")
	}
	api("commerce", "install", 1, 200)
	admin.call(t, "GET /commerce/state", "", 404)
	api("payments", "enable", 1, 409)
	api("payments", "enable", 2, 200)
	admin.call(t, "GET /commerce/state", "", 200)
	admin.call(t, "GET /payments", "", 200)
	api("commerce", "disable", 3, 409)
	api("payments", "disable", 3, 200)
	api("payments", "remove", 4, 200)
	admin.call(t, "GET /payments", "", 404)
	admin.call(t, "GET /commerce/state", "", 200)
	admin.call(t, "POST /apps", `{"action":"menu","revision":5,"hidden":["apps"]}`, 422)
	admin.call(t, "POST /apps", `{"action":"menu","revision":5,"hidden":["commerce"]}`, 200)
	s.Close()
	s = nil
	opts.Profile = "full"
	s, err = Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !s.appEnabled("commerce") || s.appEnabled("payments") || len(s.apps.value.Load().Hidden) != 1 {
		t.Fatal("lost persisted app settings")
	}
	admin = testConsole(t, s).login(t)
	api("", "full", 6, 200)
	admin.call(t, "GET /observe/tests", "", 200)
	api("", "light", 7, 200)
	admin.call(t, "GET /observe/tests", "", 404)
	api("commerce", "enable", 8, 200)
	if e := s.db.Update(func(tx *sql.Tx) error {
		_, e := commerceCreate(tx, "owner@example.test", []byte("unused"), "")
		return e
	}); e != nil {
		t.Fatal(e)
	}
	api("", "light", 9, 409)
}

func TestAppLifecycle(t *testing.T) {
	s, _ := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan string, 6)
	run := module{App: "dns", Run: func(ctx context.Context, _ *Server) { events <- "started"; <-ctx.Done(); events <- "stopped" }}
	done := make(chan struct{})
	go func() { defer close(done); s.runModule(ctx, run) }()
	expect := func(msg string) {
		t.Helper()
		select {
		case m := <-events:
			if m != msg {
				t.Fatalf("expected %s, got %s", msg, m)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing event", msg)
		}
	}
	expect("started")
	for _, act := range []string{"disable", "enable"} {
		if _, e := s.changeApps(appCommand{ID: "dns", Action: act, Revision: s.apps.value.Load().Revision}); e != nil {
			t.Fatal(e)
		}
		if act == "disable" {
			expect("stopped")
		} else {
			expect("started")
		}
	}
	cancel()
	expect("stopped")
	<-done
	var settings appConfig
	if err := persist.Load(s.db, appKey, &settings); err != nil || settings.Status["dns"] != "enabled" {
		t.Fatal("app record", err)
	}
}

func TestFavoriteMenu(t *testing.T) {
	s, _ := fixture(t)
	admin := testConsole(t, s).login(t)
	rev := s.apps.value.Load().Revision
	set := func(value string, status int) {
		t.Helper()
		admin.call(t, "POST /apps", fmt.Sprintf(`{"action":"favorites","revision":%d,"favorites":%s}`, rev, value), status)
		if status == 200 {
			rev++
		}
	}
	for _, bad := range []string{`["apps"]`, `["settings"]`, `["jobs","jobs"]`, `["<id>"]`, `[""]`} {
		set(bad, 422)
	}
	set(`["groups","routes","traffic"]`, 200)
	admin.call(t, "POST /apps", fmt.Sprintf(`{"action":"menu","revision":%d,"hidden":["traffic"]}`, rev), 200)
	rev++
	admin.call(t, "POST /apps", fmt.Sprintf(`{"action":"favorites","revision":%d,"favorites":[]}`, rev-1), 409)
	check := func(expected string) {
		t.Helper()
		var saved appConfig
		if err := persist.Load(s.db, appKey, &saved); err != nil {
			t.Fatal(err)
		}
		data, _ := admin.call(t, "GET /state", "", 200)
		var view struct {
			Menu struct {
				Favorites json.RawMessage `json:"favorites"`
			} `json:"menu"`
		}
		b, _ := json.Marshal(saved.Menu.Favorites)
		if json.Unmarshal(data, &view) != nil || string(b) != expected || string(view.Menu.Favorites) != expected ||
			len(saved.Hidden) != 1 || saved.Hidden[0] != "traffic" {
			t.Fatalf("menu did not round-trip: %+v %s", saved.Menu, view.Menu.Favorites)
		}
	}
	check(`["groups","routes","traffic"]`)
	set("[]", 200)
	check("[]")
	set("null", 200)
	if s.apps.value.Load().Menu.Favorites != nil {
		t.Fatal("failed to restore preset")
	}
}
