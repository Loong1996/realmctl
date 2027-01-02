package control

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
)

func TestMandatoryPanelSetupResumesAndGuards(t *testing.T) {
	h, _ := panelFixture(t)
	p := servePanel(t, h)
	admin := p.guest.login(t)
	initial, response := admin.call(t, "GET /state", "", 200)
	if response.Header.Get("X-HopAxis-Setup-Required") != "1" || strings.Contains(string(initial), `"history"`) {
		t.Fatal("expected only setup state on a fresh controller")
	}
	admin.call(t, "POST /keys", `{"name":"no","scope":"write"}`, 428)
	admin.call(t, "GET /audit", "", 428)
	admin.call(t, "POST /plans", `{}`, 428)
	p.guest.call(t, "GET /setup/status", "", 401)
	p.guest.call(t, "POST /setup/progress", `{}`, 401)
	progress := setupCheckpoint{Step: 2, Selection: setupSelection{Name: "青岚", Zone: "Asia/Shanghai", Layout: "classic", UseCase: "personal", Enabled: []string{"observe", "accounting"}}}
	admin.call(t, "POST /setup/progress", `{"password":"never persist this"}`, 400)
	admin.call(t, "POST /setup/progress", databaseJSON(progress), 200)
	admin.call(t, "POST /setup/progress", databaseJSON(progress), 409)
	p.stop()
	h.base.UnattendedSetup = true // cannot bypass a partially completed deployment
	p = servePanel(t, h)
	admin = p.guest.login(t)
	status, _ := admin.call(t, "GET /setup/status", "", 200)
	var snapshot struct {
		Defaults panelStartup
		Draft    setupCheckpoint
	}
	if json.Unmarshal(status, &snapshot) != nil || !snapshot.Defaults.Required || snapshot.Draft.Step != 2 || snapshot.Draft.Sequence != 1 || snapshot.Draft.Selection.Name != "青岚" || snapshot.Draft.Selection.UseCase != "personal" {
		t.Fatal(string(status))
	}
	health, _ := admin.call(t, "GET /database/health", "", 200)
	var db struct {
		Driver, Profile string
		Revision        int64
	}
	if err := json.Unmarshal(health, &db); err != nil {
		t.Fatal(err)
	}
	body := map[string]any{"password": adminTestPass, "confirm": true, "pending": true, "apps_revision": 1, "driver": db.Driver, "profile": db.Profile, "revision": db.Revision, "selection": progress.Selection}
	admin.call(t, "POST /setup/finish", databaseJSON(body), 422)
	body["new_password"] = "panel-fresh-password-2027"
	admin.call(t, "POST /setup/finish", databaseJSON(body), 409)
	body["sequence"] = snapshot.Draft.Sequence
	invalid := progress.Selection
	invalid.UseCase = "ix"
	body["selection"] = invalid
	admin.call(t, "POST /setup/finish", databaseJSON(body), 422)
	invalid = progress.Selection
	invalid.Enabled = []string{"connection-audit"}
	body["selection"] = invalid
	admin.call(t, "POST /setup/finish", databaseJSON(body), 422)
	admin.call(t, "GET /audit", "", 428)
	body["selection"] = progress.Selection
	admin.call(t, "POST /setup/finish", databaseJSON(body), 200)
	p = p.reopen(t)
	_, response = p.guest.call(t, "POST /login", `{"password":"panel-fresh-password-2027"}`, 200)
	admin = p.guest
	admin.cookie = response.Cookies()[0]
	_, response = admin.call(t, "GET /state", "", 200)
	if response.Header.Get("X-HopAxis-Setup-Required") != "" || response.Header.Get("X-HopAxis-Time-Zone") != "Asia/Shanghai" {
		t.Fatal(response.Header)
	}
	_, theme := p.guest.call(t, "GET /public/theme", "", 200)
	if theme.Header.Get("X-HopAxis-Default-Theme") != "classic" || theme.Header.Get("X-HopAxis-Site-Name") != url.PathEscape("青岚") {
		t.Fatal(theme.Header)
	}
	if p.s.apps.value.Load().Menu.UseCase != "personal" {
		t.Fatal("enabling a commerce dependency changed the selected use case")
	}
	if p.s.appEnabled("connection-audit") || !p.s.appEnabled("accounting") || !p.s.appEnabled("commerce") || !p.s.appEnabled("observe") {
		t.Fatal("wrong app selection")
	}
	admin.call(t, "GET /audit", "", 200)
	admin.call(t, "POST /setup/progress", databaseJSON(progress), 409)
	draft, err := setupDraft(p.s.db)
	if err != nil || draft.Step != 0 {
		t.Fatal(draft, err)
	}
}

func TestMandatoryPanelSetupLegacyAndAutomation(t *testing.T) {
	h, _ := panelFixture(t)
	h.base.UnattendedSetup = true
	p := servePanel(t, h)
	admin := p.guest.login(t)
	_, response := admin.call(t, "GET /state", "", 200)
	if response.Header.Get("X-HopAxis-Setup-Required") != "" {
		t.Fatal("unattended setup ignored")
	}
	// Legacy controllers can still have the optional welcome marker at
	// revision zero. Neither condition may lock out an existing deployment.
	if _, err := p.s.db.Exec("DELETE FROM kv WHERE k=?", startupKey); err != nil {
		t.Fatal(err)
	}
	if err := persist.Save(p.s.db, firstSetupKey, true); err != nil {
		t.Fatal(err)
	}
	p.stop()
	h.base.UnattendedSetup = false
	p = servePanel(t, h)
	admin = p.guest.login(t)
	_, response = admin.call(t, "GET /state", "", 200)
	if response.Header.Get("X-HopAxis-Setup-Required") != "" {
		t.Fatal("legacy install locked")
	}
	admin.call(t, "GET /audit", "", 200)
}
