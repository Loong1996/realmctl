package control

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPanelConnectionBrowser(t *testing.T) {
	if os.Getenv("HOPAXIS_TEST_PANEL_CONNECTIONS") != "1" {
		t.Skip("optional local browser test")
	}
	clearBotSettings(t)
	for _, engine := range []string{"chromium", "webkit"} {
		t.Run(engine, func(t *testing.T) {
			h, _ := panelFixture(t)
			h.base.Profile = "full"
			h.base.UnattendedSetup = true // Test an initialized panel, past the required first-run wizard.
			t.Setenv("HOPAXIS_PANEL_PORTS", "")
			t.Setenv("HOPAXIS_MANAGEMENT_ORIGINS", "")
			t.Setenv("HOPAXIS_AUTO_CHECK", "0")
			t.Setenv("HOPAXIS_MIRROR_ONLY", "1")
			p := servePanel(t, h)
			admin := p.guest.login(t)
			start := strings.Replace(selfBrowserStart, "browser=p.webkit.launch(headless=True)", `from pathlib import Path
    driver=getattr(p,engine)
    options={"headless":True}
    if engine=="chromium" and not Path(driver.executable_path).exists(): options["channel"]="chrome"
    browser=driver.launch(**options)`, 1)
			start = strings.Replace(start, "origin,admin,user=json.load(sys.stdin)", "origin,admin,user,engine,output=json.load(sys.stdin)", 1)
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "python3", "-B", "-c", start+`
    page.set_viewport_size(dict(width=345 if engine=='webkit' else 1250,height=850))
    def goto(dest):
        page.goto(origin+'/admin#'+dest,wait_until='networkidle')
    def click(name,key=''):
        q='[data-do="'+name+'"]'
        if key:q+='[data-id="'+key+'"]'
        loc(q+':visible').first.click()
    def field(name):
        return loc('#sheet [name="'+name+'"]')
    def edit(key):
        loc('#sheet [data-do=settings-edit][data-id="'+key+'"]').click()
        expect(loc('#sheet [data-config="'+key+'"]')).to_be_visible()
    def save():
        expect(field('password')).to_have_count(0)
        field('confirm').check()
        loc('#sheet button[type=submit]').click()
        expect(loc('[data-config-row]')).to_have_count(0)
    def shot(name):
        assert page.evaluate("document.querySelector('#sheet .sheet-body').scrollWidth<=document.querySelector('#sheet .sheet-body').clientWidth+2")
        if output:page.screenshot(path=output+'-'+name+'.png')
    goto('handoff')
    click('panel-https')
    edit('panel-access')
    field('value-origins').fill('https://controller.example.org')
    field('value-ports').fill('12345')
    shot('origins')
    save()
    expect(field('origin').locator('option[value="https://controller.example.org"]')).to_have_count(1)
    expect(field('port').locator('option[value="12345"]')).to_have_count(1)
    shot('tls')
    edit('panel-ca')
    expect(field('value-pem')).to_be_visible()
    click('close')
    goto('database')
    click('database-action','copy')
    edit('db-profiles')
    field('value-name').fill('staging')
    field('value-driver').select_option('mysql')
    field('value-host').fill('db.example.org')
    field('value-database').fill('private_db')
    field('value-user').fill('operator')
    shot('db')
    field('value-password').fill('synthetic-password-only')
    save()
    expect(field('target').locator('option[value="web:staging.mysql"]')).to_have_count(1)
    edit('db-profiles')
    expect(field('value-password')).to_have_value('')
    expect(field('value-password')).to_have_attribute('data-keep','yes')
    click('close')
    goto('bot-hub')
    click('settings-edit','telegram')
    expect(field('value-token')).to_be_visible()
    field('value-token').fill('123456:bot_synthetic_token_11111')
    save()
    click('settings-edit','telegram')
    expect(field('value-token')).to_have_value('')
    expect(field('value-token')).to_have_attribute('data-keep','yes')
    shot('telegram')
    click('close')
    click('settings-edit','discord')
    expect(field('value-application_id')).to_be_visible()
    shot('discord')
    click('close')
    click('settings-edit','bot-portal')
    field('value-origin').fill('https://portal.example.org')
    save()
    browser.close()
`)
			out := os.Getenv("HOPAXIS_TEST_CONNECTION_SHOTS")
			if out != "" {
				out = filepath.Join(out, engine)
			}
			input, _ := json.Marshal([]string{strings.TrimSuffix(admin.base, "/api/v2"), admin.cookie.Value, "unused", engine, out})
			cmd.Stdin = strings.NewReader(string(input))
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("%v: %s", e, b)
			}
			if p.s.botToken("telegram") != "" || p.s.botPortal() != "https://portal.example.org/portal" || p.port == 12345 {
				t.Fatal("unexpected implicit behavior")
			}
		})
	}
}
