package control

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Loong1996/HopAxis/v2/internal/identity"
	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const modelSave = "POST /assistant/provider-settings"
const modelSetup = "GET /assistant/config"

func localModels(t *testing.T, hit *atomic.Int32) *httptest.Server {
	t.Helper()
	for _, k := range []string{"HOPAXIS_AI_ENDPOINT", "HOPAXIS_AI_PROFILES", "HOPAXIS_AI_MODEL", "HOPAXIS_AI_API_KEY", "HOPAXIS_MCP_TOKEN"} {
		t.Setenv(k, "")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit.Add(1)
		if r.Header.Get("Cookie") != "" || r.Header.Get("Origin") != "" {
			t.Error("credential boundary")
		}
		switch r.URL.Path {
		case "/v1/models":
			if r.Method != "GET" {
				t.Error(r.Method)
			}
			fmt.Fprintf(w, `{"data":[{"id":"green-v1"},{"id":"green-v1"},{"id":%q}]}`, assistantTestKey)
		case "/v1/chat/completions":
			if r.Method != "POST" {
				t.Error(r.Method)
			}
			raw, _ := io.ReadAll(r.Body)
			assistantCheckPublic(t, raw)
			if !strings.Contains(string(raw), "green-v1") {
				t.Error("model missing")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"OK"}}]}`)
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestAssistantManagedEndToEnd(t *testing.T) {
	var hits atomic.Int32
	mock := localModels(t, &hits)
	s, _ := fixture(t)
	guest := testConsole(t, s)
	admin := guest.login(t)
	values := map[string]any{"action": "save", "confirm": true, "version": 0, "name": "本地档案", "endpoint": mock.URL, "api_key": assistantTestKey, "model": "green-v1", "temperature": 0.2, "max_tokens": 200, "local": true, "make_default": true}
	guest.call(t, modelSave, accessJSON(values), 401)
	admin.call(t, modelSave, accessJSON(values), 403)
	values["password"] = adminTestPass
	raw, _ := admin.call(t, modelSave, accessJSON(values), 200)
	var saved struct{ ID string }
	if json.Unmarshal(raw, &saved) != nil || !strings.HasPrefix(saved.ID, "web-") {
		t.Fatal("ID not returned")
	}
	var settings assistantSettings
	if persist.Load(s.db, assistantProfilesKey, &settings) != nil || !strings.HasPrefix(settings.Web[saved.ID], "enc1.") || strings.Contains(settings.Web[saved.ID], assistantTestKey) {
		t.Fatal("raw storage")
	}
	if _, e := identity.OpenMaterial(s.auth.Root.Key, "assistant/provider/other", settings.Web[saved.ID]); e == nil {
		t.Fatal("ciphertext can move")
	}
	pub := func() publicModel {
		t.Helper()
		raw, _ := admin.call(t, modelSetup, "", 200)
		assistantCheckPublic(t, raw)
		var data struct {
			Providers []publicModel
			Provider  string
			Enabled   bool
		}
		if json.Unmarshal(raw, &data) != nil || len(data.Providers) != 1 || data.Provider != saved.ID || data.Enabled || strings.Contains(string(raw), "chat/completions") {
			t.Fatal("settings visibility")
		}
		return data.Providers[0]
	}
	item := pub()
	if item.Source != "panel" || !item.KeySet || hits.Load() != 0 {
		t.Fatal("implicit transmission")
	}
	probe := map[string]any{"id": saved.ID, "binding": item.Binding, "host": item.Host, "version": 1, "confirm": true}
	models, _ := admin.call(t, "POST /assistant/models", accessJSON(probe), 200)
	if strings.TrimSpace(string(models)) != `{"models":["green-v1"]}` {
		t.Error(string(models))
	}
	admin.call(t, "POST /assistant/verify", accessJSON(probe), 200)
	if hits.Load() != 2 {
		t.Fatal("probe count")
	}
	admin.call(t, "POST /assistant/config", accessJSON(map[string]any{"binding": item.Binding, "enabled": true}), 200)
	admin.call(t, "POST /assistant/chat", `{"analyze":true,"question":"节点"}`, 409)
	admin.call(t, "POST /assistant/chat", accessJSON(map[string]any{"analyze": true, "binding": item.Binding, "question": "节点"}), 200)
	values["version"], values["id"], values["api_key"] = 1, saved.ID, ""
	values["endpoint"] = "http://127.0.0.1:9888"
	admin.call(t, modelSave, accessJSON(values), 422)
	values["endpoint"] = ""
	admin.call(t, modelSave, accessJSON(values), 200)
	if next := pub(); !next.KeySet || next.Binding == item.Binding {
		t.Fatal("save didn't preserve key and withdraw consent")
	}
	admin.call(t, "POST /assistant/verify", accessJSON(probe), 409)
	admin.call(t, modelSave, accessJSON(values), 409)
	values["version"], values["clear_key"] = 2, true
	admin.call(t, modelSave, accessJSON(values), 200)
	if pub().KeySet {
		t.Fatal("key persisted")
	}
	admin = testConsole(t, s).login(t)
	admin.call(t, modelSave, accessJSON(map[string]any{"action": "delete", "id": saved.ID, "version": 3, "password": adminTestPass, "confirm": true}), 200)
	raw, _ = admin.call(t, modelSetup, "", 200)
	var cfg struct {
		Provider  string
		Providers []publicModel
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.Provider != "" || len(cfg.Providers) != 0 || hits.Load() != 3 {
		t.Fatal("profile removal")
	}
	logs, _ := admin.call(t, "GET /audit", "", 200)
	assistantCheckPublic(t, logs)
}

func TestAssistantManagedEnvironmentAndMCP(t *testing.T) {
	var hits atomic.Int32
	mock := localModels(t, &hits)
	t.Setenv("HOPAXIS_AI_ENDPOINT", mock.URL+"/v1/chat/completions")
	t.Setenv("HOPAXIS_AI_MODEL", "green-v1")
	t.Setenv("HOPAXIS_MCP_TOKEN", assistantTestToken)
	s, _ := fixture(t)
	guest := testConsole(t, s)
	admin := guest.login(t)
	input := modelChange{Action: "save", modelInput: modelInput{managedModel: managedModel{Name: "另一个模型", Endpoint: mock.URL, Local: true}}, lifecycleApproval: lifecycleApproval{Password: adminTestPass, Confirm: true}}
	input.MaxTokens = 512
	input.Model = "green-v1"
	admin.call(t, modelSave, accessJSON(input), 200)
	raw, _ := admin.call(t, modelSetup, "", 200)
	var cfg struct {
		Provider  string
		Providers []publicModel
	}
	if json.Unmarshal(raw, &cfg) != nil || cfg.Provider != "default" || len(cfg.Providers) != 2 || cfg.Providers[1].KeySet {
		t.Fatal("environment precedence")
	}
	admin.call(t, "POST /assistant/verify", accessJSON(map[string]any{"id": cfg.Providers[1].ID, "host": cfg.Providers[1].Host, "version": 1, "binding": cfg.Providers[1].Binding, "confirm": true}), 200)
	if hits.Load() != 1 {
		t.Fatal("keyless test")
	}
	admin.call(t, modelSave, accessJSON(map[string]any{"version": 1, "action": "select", "id": cfg.Providers[1].ID, "confirm": true, "password": adminTestPass}), 200)
	card, token := issueAssistantClient(t, admin, "admin", []string{"hopaxis_nodes"})
	mcp := guest
	mcp.token = token
	mcpCallFor(t, mcp, "nodes", "{}")
	req := mcpRequest{Action: "rotate", ID: card.ID, Owner: card.Owner, Name: "重签", Tools: []string{"hopaxis_routes"}, Days: 2}
	reply, _ := admin.call(t, "POST /assistant/clients", accessJSON(req), 200)
	var data struct{ Ticket, Token string }
	if json.Unmarshal(reply, &data) != nil || data.Ticket == "" {
		t.Fatal("preview")
	}
	req.Ticket = data.Ticket
	admin.call(t, "POST /assistant/clients", accessJSON(req), 403)
	req.lifecycleApproval = lifecycleApproval{Password: adminTestPass, Confirm: true}
	reply, _ = admin.call(t, "POST /assistant/clients", accessJSON(req), 200)
	if json.Unmarshal(reply, &data) != nil || data.Token == "" || data.Token == token {
		t.Fatal("rotation")
	}
	mcp.call(t, "POST /mcp", "{}", 401)
	mcp.token = data.Token
	mcpCallFor(t, mcp, "nodes", "{}", "-32602")
	mcpCallFor(t, mcp, "routes", "{}")
	allow := func(version int, enabled bool) {
		admin.call(t, modelSave, accessJSON(map[string]any{"version": version, "action": "mcp", "mcp_enabled": enabled, "legacy_enabled": false, "confirm": true, "password": adminTestPass}), 200)
	}
	allow(2, false)
	mcp.call(t, "POST /mcp", "{}", 404)
	allow(3, true)
	mcpCallFor(t, mcp, "routes", "{}")
	mcp.token = assistantTestToken
	mcp.call(t, "POST /mcp", "{}", 401)
}

func TestAssistantManagedBrowser(t *testing.T) {
	if os.Getenv("HOPAXIS_TEST_ASSISTANT_UI") != "1" {
		t.Skip("optional local browsers")
	}
	for _, engine := range []string{"chromium", "webkit"} {
		t.Run(engine, func(t *testing.T) {
			var hits atomic.Int32
			mock := localModels(t, &hits)
			s, _ := fixture(t)
			admin := testConsole(t, s).login(t)
			ctx, cancel := context.WithTimeout(t.Context(), 75*time.Second)
			defer cancel()
			start := strings.Replace(selfBrowserStart, "browser=p.webkit.launch(headless=True)", `from pathlib import Path
    engine='`+engine+`'
    driver=getattr(p,engine)
    options={"headless":True}
    if engine=="chromium" and not Path(driver.executable_path).exists(): options["channel"]="chrome"
    browser=driver.launch(**options)`, 1)
			start = strings.Replace(start, "origin,admin,user=json.load(sys.stdin)", "origin,admin,user,url,output=json.load(sys.stdin)", 1)
			cmd := exec.CommandContext(ctx, "python3", "-B", "-c", start+`
    page.set_viewport_size(dict(width=320 if engine=='webkit' else 1140,height=820))
    page.goto(origin+'/admin#assistant',wait_until='networkidle')
    def click(action):
        loc('[data-do="'+action+'"]').first.click()
    def field(key):
        return loc('#sheet [name="'+key+'"]')
    def proceed():
        loc('#sheet button[type="submit"]').click()
    def approve():
        expect(field('password')).to_have_count(0)
        field('confirm').check()
        proceed()
    def shot(stage):
        assert page.evaluate("document.querySelector('#sheet .sheet-body').scrollWidth<=document.querySelector('#sheet .sheet-body').clientWidth+2")
        if output:
            page.screenshot(path=output+'-'+stage+'.png')
    click('assistant-settings')
    click('assistant-model-new')
    field('name').fill('本地验证')
    field('endpoint').fill(url)
    field('local').check()
    shot('editor')
    field('api_key').fill('private-mock-auth-value')
    click('assistant-model-discover')
    approve()
    expect(loc('#assistant-models option')).to_have_count(1)
    field('model').fill('green-v1')
    proceed()
    expect(loc('#sheet')).not_to_contain_text('private-mock-auth-value')
    approve()
    expect(loc('.assistant-provider')).to_contain_text('本地验证')
    expect(field('enabled')).not_to_be_checked()
    shot('list')
    click('assistant-model-verify')
    proceed()
    expect(loc('#toast')).to_contain_text('模型验证通过')
    click('assistant-model-edit')
    expect(field('api_key')).to_have_value('')
    field('clear_key').check()
    proceed()
    approve()
    expect(loc('.assistant-provider')).to_contain_text('未使用密钥')
    click('assistant-mcp-policy')
    field('mcp_enabled').uncheck()
    approve()
    expect(loc('#sheet')).to_contain_text('已暂停')
    click('assistant-model-delete')
    approve()
    expect(loc('.assistant-provider')).to_have_count(0)
    expect(loc('#sheet')).to_contain_text('还没有模型')
    browser.close()
`)
			out := os.Getenv("HOPAXIS_TEST_ASSISTANT_SHOTS")
			if out != "" {
				out = filepath.Join(out, engine)
			}
			raw, _ := json.Marshal([]string{strings.TrimSuffix(admin.base, "/api/v2"), admin.cookie.Value, "unused", mock.URL, out})
			cmd.Stdin = strings.NewReader(string(raw))
			if b, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("%v: %s", e, b)
			}
			if hits.Load() != 2 {
				t.Fatal(hits.Load())
			}
		})
	}
}
