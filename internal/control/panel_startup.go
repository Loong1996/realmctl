package control

import (
	"database/sql"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/Loong1996/HopAxis/v2/internal/persist"
)

// The older marker only controlled an optional dashboard hint. An absent
// startupKey always means a pre-existing identity, even for empty catalogs.
const startupKey = "panel/startup/v2"
const setupDraftKey = "panel/setup-draft/v1"

type panelStartup struct {
	Required bool   `json:"required"`
	Name     string `json:"name"`
	Zone     string `json:"zone"`
	Layout   string `json:"layout"`
}

// Intentionally no authentication fields. Passwords, OTPs, key material
// and listener approvals are never stored with the resume point.
type setupSelection struct {
	Name    string   `json:"name"`
	Zone    string   `json:"zone"`
	Layout  string   `json:"layout"`
	UseCase string   `json:"use_case,omitempty"`
	Enabled []string `json:"enabled"`
}
type setupCheckpoint struct {
	Step      int             `json:"step"`
	Sequence  int64           `json:"sequence"`
	Selection setupSelection  `json:"selection"`
	Listeners *listenerChange `json:"listeners,omitempty"`
}

var setupZones = []string{"", "UTC", "Asia/Shanghai", "Asia/Hong_Kong", "Asia/Singapore", "Asia/Tokyo", "Europe/London", "Europe/Berlin", "America/New_York", "America/Los_Angeles"}

// Only the managed HTTPS service offers the browser wizard. The standalone
// handler has no restart coordinator and cannot be used to finish setup.
func (p *PanelSession) allowSetupRequest(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return true
	}
	switch r.URL.Path {
	case "/api/v2/login", "/api/v2/logout", "/api/v2/public/theme":
		return true
	}
	// Existing node credentials remain valid during a trial or a restore.
	if strings.HasPrefix(r.URL.Path, "/api/v2/node/") || strings.HasPrefix(r.URL.Path, "/api/v2/public/theme/") {
		return true
	}
	if !p.s.primaryAdmin(r) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("Authorization") != "" {
			write(w, nil, problem(403, "初始化仅限主管理员"))
		} else {
			write(w, nil, problem(401, "请用主管理员登录"))
		}
		return false
	}
	switch r.URL.Path {
	case "/api/v2/state", "/api/v2/admin/verify", "/api/v2/admin/verification",
		"/api/v2/recovery/check", "/api/v2/setup/status", "/api/v2/setup/progress", "/api/v2/setup/finish",
		"/api/v2/panel/status", "/api/v2/panel/preview", "/api/v2/panel/apply", "/api/v2/panel/decision",
		"/api/v2/console-settings/panel-access", "/api/v2/console-settings/panel-ca",
		"/api/v2/admin/factor", "/api/v2/admin/factor/setup", "/api/v2/admin/factor/enable",
		"/api/v2/admin/factor/rotate", "/api/v2/admin/factor/disable",
		"/api/v2/security/listeners", "/api/v2/apps", "/api/v2/database/health", "/api/v2/database/managed",
		"/api/v2/console-settings/db-profiles", "/api/v2/database/test", "/api/v2/database/upload",
		"/api/v2/database/review", "/api/v2/database/apply", "/api/v2/database/job":
		return true
	}
	w.Header().Set("Cache-Control", "no-store")
	write(w, nil, problem(http.StatusPreconditionRequired, "请先在管理面板完成初始化"))
	return false
}

func (v setupSelection) validate() error {
	if !validThemeName(v.Name, 24) {
		return problem(422, "站点名称限 24 个字符，可含文字、数字、空格、下划线、中点、& 和短横线，首尾不留空白")
	}
	if !slices.Contains(setupZones, v.Zone) ||
		(v.Layout != "qinglan" && v.Layout != "classic") {
		return problem(422, "请核对站点名称、时区和默认主题")
	}
	// Empty is reserved for checkpoints and clients from before the two presets.
	if v.UseCase != "" && v.UseCase != "personal" && v.UseCase != "business" {
		return problem(422, "使用场景无效")
	}
	if v.Enabled == nil || len(v.Enabled) > len(appDefinitions) {
		return problem(422, "应用数量无效")
	}
	for i, id := range v.Enabled {
		if id == "connection-audit" || slices.Contains(v.Enabled[:i], id) ||
			!slices.ContainsFunc(appDefinitions, func(a appDefinition) bool { return a.ID == id }) {
			return problem(422, "初始化应用选择无效，连接审计须单独安装并授权")
		}
	}
	return nil
}

func setupDraft(db persist.DB) (v setupCheckpoint, err error) {
	err = persist.Load(db, setupDraftKey, &v)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}
func (p *PanelSession) progress(r *http.Request) (any, error) {
	var q setupCheckpoint
	if err := decode(r, &q); err != nil {
		return nil, err
	}
	if !p.s.startup.Required || q.Step < 1 || q.Step > 6 {
		return nil, problem(409, "当前无需首次初始化或步骤无效")
	}
	if q.Listeners != nil {
		for _, v := range []*nodeBinding{q.Listeners.TCP, q.Listeners.HTTP} {
			if v != nil {
				if e := v.normalize(); e != nil {
					return nil, e
				}
			}
		}
	}
	if err := q.Selection.validate(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped.Load() || !p.s.primaryAdmin(r) {
		return nil, problem(401, "请重新登录")
	}
	err := p.s.db.Update(func(tx *sql.Tx) error {
		prev, e := setupDraft(tx)
		if e != nil {
			return e
		}
		if prev.Sequence != q.Sequence {
			return problem(409, "初始化进度已在其他窗口更新，请刷新")
		}
		q.Sequence++
		return persist.Save(tx, setupDraftKey, q)
	})
	return q, err
}

// Called by finish under the application gate, inside the password-change
// transaction. The subsequent controller reopen picks up both changes.
func (s *Server) applyStartup(tx *sql.Tx, q *setupSelection, sequence int64) error {
	if s.startup.Required {
		draft, err := setupDraft(tx)
		if err != nil {
			return err
		}
		if draft.Sequence != sequence {
			return problem(409, "初始化进度已在其他窗口更新，请刷新")
		}
	}
	cfg := s.startup
	cfg.Required = false
	if q != nil {
		if err := q.validate(); err != nil {
			return err
		}
		cfg.Name, cfg.Zone, cfg.Layout = q.Name, q.Zone, q.Layout
		old := s.apps.value.Load().appConfig
		next := old.next()
		if q.UseCase != "" {
			next.Menu.UseCase = q.UseCase
		}
		for _, a := range appDefinitions {
			if a.ID != "connection-audit" && next.Status[a.ID] == "enabled" {
				next.Status[a.ID] = "disabled"
			}
		}
		for _, id := range q.Enabled {
			if err := enableAppChain(next.Status, id, map[string]bool{}); err != nil {
				return err
			}
		}
		if next.Status["connection-audit"] != old.Status["connection-audit"] {
			return problem(422, "连接审计须单独安装并授权")
		}
		if !maps.Equal(next.Status, old.Status) || next.Menu.UseCase != old.Menu.UseCase {
			if err := saveAppConfig(tx, old, next, false); err != nil {
				return err
			}
			if err := audit(tx, "admin", "app_setup", strings.Join(q.Enabled, ",")); err != nil {
				return err
			}
		}
	}
	if err := persist.Save(tx, startupKey, cfg); err != nil {
		return err
	}
	return persist.Save(tx, setupDraftKey, setupCheckpoint{})
}
