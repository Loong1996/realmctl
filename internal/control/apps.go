package control

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/Loong1996/HopAxis/v2/internal/nativepack"
	"github.com/Loong1996/HopAxis/v2/internal/persist"
	"github.com/Loong1996/HopAxis/v2/internal/spec"
)

// Native workers are either linked or pinned at build time. An application
// manifest cannot authorize executable code. The installed set controls
// server endpoints, background workers and discovery by the UI.
type appDefinition struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Requires    []string `json:"requires,omitempty"`
	Pages       []string `json:"pages,omitempty"`
}

var appDefinitions = []appDefinition{
	{"themes", "主题外观", "安装主题包并统一品牌与导航布局。", nil, []string{"themes"}},
	{"sources", "来源分析", "按需统计来源、节点与线路。采集默认关闭，须另行授权。", nil, []string{"sources"}},
	{"observe", "链路监控", "延迟、链路诊断、吞吐测试和定时探测。", nil, []string{"observe", "health-probes", "carrier-tests"}},
	{"dns", "动态 DNS", "按授权记录同步地址和入口组。", nil, []string{"dns"}},
	{"notifications", "通知与日报", "异常提醒、定时日报与投递记录。", nil, []string{"notifications"}},
	{"statusboard", "状态看板", "管理在线率、故障记录和可选公开页面。", nil, []string{"statusboard"}},
	{"commerce", "用户与套餐", "客户门户、套餐、续费、自助转发、按量计费和共享额度。", nil, []string{"commerce", "selfservice", "renewals", "metered", "account-limits"}},
	{"payments", "在线支付", "充值收银台与渠道配置。停用后保留已创建订单的回调。", []string{"commerce"}, []string{"payments"}},
	{"accounting", "经营概览", "资金流向、每日账目和用量排行。", []string{"commerce"}, []string{"accounting"}},
	{"tickets", "工单支持", "客户支持、分类、指派与反馈。", []string{"commerce"}, nil},
	{"bulletins", "客户公告", "可定时发布、指定账户和查看阅读反馈。", []string{"commerce"}, []string{"bulletins"}},
	{"bots", "个人机器人", "门户绑定、本人规则、私聊确认及管理员授权。", []string{"commerce"}, nil},
	{"assistant", "运维助手", "运行诊断、逐步确认变更与只读 MCP。", nil, []string{"assistant"}},
}

const appKey = "application-center/v1"

type appConfig struct {
	Revision int64                `json:"revision"`
	Status   map[string]string    `json:"status"`
	Hidden   []string             `json:"hidden,omitempty"`
	Menu     spec.MenuPreferences `json:"menu,omitzero"`
}
type appSnapshot struct {
	appConfig
	changed chan struct{}
}
type appRegistry struct {
	gate   sync.RWMutex
	market sync.Mutex
	value  atomic.Pointer[appSnapshot]
}

func appDefaults(profile string) appConfig {
	cfg := appConfig{Revision: 1, Status: map[string]string{}}
	if profile != "light" {
		for _, d := range appDefinitions {
			cfg.Status[d.ID] = "enabled"
		}
	}
	return cfg
}
func (a *appRegistry) load(db persist.DB) error {
	var cfg appConfig
	err := persist.Load(db, appKey, &cfg)
	if errors.Is(err, sql.ErrNoRows) {
		cfg = appDefaults("full")
	} else if err != nil {
		return err
	}
	if err = validateApps(cfg); err != nil {
		return err
	}
	a.value.Store(&appSnapshot{cfg, make(chan struct{})})
	return nil
}
func (s *Server) appEnabled(id string) bool {
	snap := s.apps.value.Load()
	return id == "" || snap == nil || snap.Status[id] == "enabled"
}
func validateApps(c appConfig) error {
	if c.Revision < 1 || c.Status == nil {
		return errors.New("应用中心配置损坏")
	}
	for _, d := range appDefinitions {
		v := c.Status[d.ID]
		if v != "enabled" && v != "disabled" && v != "" {
			return fmt.Errorf("应用 %s 状态无效", d.ID)
		}
		if v != "enabled" {
			continue
		}
		for _, dep := range d.Requires {
			if c.Status[dep] != "enabled" {
				return problem(409, "请先停用依赖应用「"+d.Name+"」")
			}
		}
	}
	return nil
}
func (c appConfig) off() []string {
	var pages []string
	for _, d := range appDefinitions {
		if c.Status[d.ID] != "enabled" {
			pages = append(pages, d.Pages...)
		}
	}
	return pages
}
func (s *Server) disabledPages() []string {
	if v := s.apps.value.Load(); v != nil {
		pages := v.off()
		if p := s.records.policy.Load(); p == nil || !p.Installed {
			pages = append(pages, "security-records")
		}
		return pages
	}
	return nil
}
func (s *Server) portalApps() map[string]bool {
	result := map[string]bool{}
	for _, id := range []string{"tickets", "payments", "bots", "bulletins", "observe", "assistant"} {
		result[id] = s.appEnabled(id)
	}
	return result
}

// Each worker is joined on deactivation before the next one is started.
// Unrelated menu changes leave in-flight work and timer phases untouched.
func (s *Server) runModule(ctx context.Context, m module) {
	if m.App == "" {
		m.Run(ctx, s)
		return
	}
	var stop context.CancelFunc
	var joined chan struct{}
	shutdown := func() {
		if stop != nil {
			stop()
			<-joined
			stop = nil
		}
	}
	defer shutdown()
	for ctx.Err() == nil {
		cfg := s.apps.value.Load()
		if cfg.Status[m.App] != "enabled" {
			shutdown()
		} else if stop == nil {
			child, cancel := context.WithCancel(ctx)
			stop = cancel
			joined = make(chan struct{})
			go func(done chan struct{}) { defer close(done); m.Run(child, s) }(joined)
		}
		select {
		case <-ctx.Done():
			return
		case <-cfg.changed:
		}
	}
}

type configuredMux struct {
	revision int64
	mux      *http.ServeMux
}

type settingsMount struct {
	mu      sync.Mutex
	module  module
	current atomic.Pointer[configuredMux]
}

func (m *settingsMount) routes(s *Server) *http.ServeMux {
	// A module can depend on multiple independently edited sections.
	var revision int64
	for id := range strings.SplitSeq(m.module.Settings, ",") {
		revision = max(revision, s.setting(id).Revision)
	}
	if v := m.current.Load(); v != nil && v.revision == revision {
		return v.mux
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if v := m.current.Load(); v != nil && v.revision == revision {
		return v.mux
	}
	mux := http.NewServeMux()
	m.module.Routes(s, mux)
	m.current.Store(&configuredMux{revision, mux})
	return mux
}

type mountedApp struct {
	live *settingsMount
	id   string
	mux  *http.ServeMux
}

func (s *Server) mountApps(core *http.ServeMux) http.Handler {
	var mounts []mountedApp
	byID := map[string]*http.ServeMux{}
	appMux := func(id string) *http.ServeMux {
		if id == "" {
			return core
		}
		if x := byID[id]; x != nil {
			return x
		}
		x := http.NewServeMux()
		byID[id] = x
		mounts = append(mounts, mountedApp{id: id, mux: x})
		return x
	}
	s.observeRoutes(appMux("observe"))
	for _, m := range modules {
		if m.Routes != nil && m.Settings != "" {
			group := &settingsMount{module: m}
			group.routes(s)
			mounts = append(mounts, mountedApp{id: m.App, live: group})
		} else if m.Routes != nil {
			m.Routes(s, appMux(m.App))
		}
	}
	s.appRoutes(core)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/api/v2/state" || path == "/api/v2/logout" {
			if s.appEnabled("commerce") {
				w.Header().Set("X-HopAxis-Portal", "enabled")
			} else {
				w.Header().Set("X-HopAxis-Portal", "disabled")
			}
		}
		if strings.HasPrefix(path, "/api/v2/node/") || path == "/api/v2/state" || strings.HasPrefix(path, "/assets/") {
			core.ServeHTTP(w, r)
			return
		}
		for _, a := range mounts {
			if a.live != nil {
				s.console.gate.RLock()
				a.mux = a.live.routes(s)
			}
			_, pattern := a.mux.Handler(r)
			if pattern == "" {
				if a.live != nil {
					s.console.gate.RUnlock()
				}
				continue
			}
			if a.live != nil {
				defer s.console.gate.RUnlock()
			}
			if a.id == "" {
				a.mux.ServeHTTP(w, r)
				return
			}
			// An already initiated gateway transaction must remain settleable.
			pending := a.id == "payments" && (strings.HasPrefix(path, "/api/v2/pay/hook/") || strings.HasPrefix(path, "/api/v2/pay/orders/"))
			s.apps.gate.RLock()
			defer s.apps.gate.RUnlock()
			if !pending && !s.appEnabled(a.id) && !(a.id == "commerce" && path == "/api/v2/portal/logout") {
				write(w, nil, problem(404, "该应用未启用，请在应用中心启用后重试"))
				return
			}
			a.mux.ServeHTTP(w, r)
			return
		}
		if (path == "/portal" && !s.appEnabled("commerce")) || (path == "/pay" && !s.appEnabled("payments")) || (path == "/status" && !s.appEnabled("statusboard")) {
			http.Error(w, "此页面尚未启用", http.StatusNotFound)
			return
		}
		core.ServeHTTP(w, r)
	})
}

type appCommand struct {
	Action    string   `json:"action"`
	ID        string   `json:"id"`
	Revision  int64    `json:"revision"`
	Hidden    []string `json:"hidden"`
	Favorites []string `json:"favorites"`
}

func appResponse(c appConfig) map[string]any {
	return map[string]any{"revision": c.Revision, "status": c.Status, "hidden": c.Hidden, "menu": c.Menu, "apps": appDefinitions}
}
func (s *Server) appRoutes(mux *http.ServeMux) {
	if nativepack.Split {
		s.adminRoute(mux, "POST /apps/native", s.nativeChange)
	}
	s.adminRoute(mux, "GET /apps", func(r *http.Request) (any, error) {
		s.apps.gate.RLock()
		defer s.apps.gate.RUnlock()
		out := appResponse(s.apps.value.Load().appConfig)
		if nativepack.Split {
			out["native"] = nativepack.Inventory()
		}
		v, err := loadMarket(s.db)
		if err != nil {
			return nil, err
		}
		var enabled []appDefinition
		svc := newMarketService(s)
		affected := map[string][]string{}
		for _, a := range appDefinitions {
			if s.appEnabled(a.ID) {
				for _, dep := range a.Requires {
					affected[dep] = append(affected[dep], a.Name)
				}
			}
		}
		for id, m := range v.Modules {
			if m.Status != "enabled" {
				continue
			}
			for _, dep := range m.Package.Requires {
				if !strings.HasPrefix(dep.ID, "mod-") {
					affected[dep.ID] = append(affected[dep.ID], m.Package.Name+" ("+id+")")
				}
			}
			if svc.blocked(v, m.Package) == "" {
				enabled = append(enabled, appDefinition{ID: id, Name: m.Package.Name, Description: m.Package.Description})
			}
		}
		for _, list := range affected {
			slices.Sort(list)
		}
		out["dependents"] = affected
		if len(enabled) != 0 {
			slices.SortFunc(enabled, func(a, b appDefinition) int { return strings.Compare(a.ID, b.ID) })
			out["modules"] = enabled
		}
		return out, nil
	})
	s.adminRoute(mux, "POST /apps", func(r *http.Request) (any, error) {
		var cmd appCommand
		if e := decode(r, &cmd); e != nil {
			return nil, e
		}
		return s.changeApps(cmd)
	})
}

func (c appConfig) next() appConfig {
	c.Revision++
	c.Status = maps.Clone(c.Status)
	// Hidden and Favorites are immutable in snapshots. Replace whole lists on edit.
	return c
}

func (s *Server) changeApps(cmd appCommand) (any, error) {
	s.apps.gate.Lock()
	defer s.apps.gate.Unlock()
	old := s.apps.value.Load()
	if old.Revision != cmd.Revision {
		return nil, problem(409, "应用设置已更新，请刷新后重新确认")
	}
	cfg := old.next()
	i := slices.IndexFunc(appDefinitions, func(d appDefinition) bool { return d.ID == cmd.ID })
	switch cmd.Action {
	case "menu", "favorites":
		pages := cmd.Hidden
		if cmd.Action == "favorites" {
			pages = cmd.Favorites
		}
		if len(pages) > 96 {
			return nil, problem(400, "菜单项过多")
		}
		for j, page := range pages {
			fixed := page == "apps" || page == "settings" || (cmd.Action == "menu" && (page == "routes" || page == "staff"))
			if fixed || len(page) > 40 || page == "" || strings.Trim(page, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" || slices.Contains(pages[:j], page) {
				return nil, problem(422, "菜单项无效或已重复")
			}
		}
		if cmd.Action == "favorites" {
			cfg.Menu.Favorites = slices.Clone(pages)
		} else {
			cfg.Hidden = slices.Clone(pages)
		}
	case "light", "full":
		cfg.Status = appDefaults(cmd.Action).Status
	case "install", "enable", "disable", "remove":
		if i < 0 {
			return nil, problem(404, "应用不在本机目录中")
		}
		switch cmd.Action {
		case "install":
			if cfg.Status[cmd.ID] != "" {
				return nil, problem(409, "应用已安装")
			}
			cfg.Status[cmd.ID] = "disabled"
		case "enable":
			if err := enableAppChain(cfg.Status, cmd.ID, map[string]bool{}); err != nil {
				return nil, err
			}
		case "disable":
			if cfg.Status[cmd.ID] != "enabled" {
				return nil, problem(409, "应用未启用")
			}
			cfg.Status[cmd.ID] = "disabled"
		case "remove":
			if cfg.Status[cmd.ID] == "enabled" {
				return nil, problem(409, "请先停用应用")
			}
			delete(cfg.Status, cmd.ID)
		}
	default:
		return nil, problem(400, "不支持的应用操作")
	}
	err := s.db.Update(func(tx *sql.Tx) error {
		if err := saveAppConfig(tx, old.appConfig, cfg, cmd.Action == "light"); err != nil {
			return err
		}
		return audit(tx, "admin", "app_"+cmd.Action, cmd.ID)
	})
	if err != nil {
		return nil, err
	}
	s.apps.value.Store(&appSnapshot{cfg, make(chan struct{})})
	if cfg.Status["sources"] != "enabled" {
		s.sources.stop()
	}
	close(old.changed)
	return appResponse(cfg), nil
}

// The setup wizard commits the app selection and the new credentials together.
// Keep normal app validation, module dependencies and customer safeguards intact.
func saveAppConfig(tx *sql.Tx, old, cfg appConfig, light bool) error {
	if err := validateApps(cfg); err != nil {
		return err
	}
	if nativepack.Split {
		for _, id := range nativepack.IDs {
			if cfg.Status[id] == "enabled" && old.Status[id] != "enabled" && !nativepack.Ready(id) {
				return problem(409, nativepack.Missing.Error()+" · "+id)
			}
		}
	}
	if old.Status["commerce"] == "enabled" && cfg.Status["commerce"] != "enabled" {
		var n int
		if err := tx.QueryRow("SELECT count(*) FROM commerce_accounts").Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return problem(409, "已有客户账户，请保留用户与套餐应用。仅精简界面时请在菜单偏好中隐藏。")
		}
	}
	if err := marketAppChange(tx, old, cfg, light); err != nil {
		return err
	}
	if err := persist.Save(tx, appKey, cfg); err != nil {
		return err
	}
	return nil
}

// Validate the whole dependency chain before the transaction commits.
func enableAppChain(status map[string]string, id string, visiting map[string]bool) error {
	i := slices.IndexFunc(appDefinitions, func(a appDefinition) bool { return a.ID == id })
	if i < 0 || visiting[id] {
		return problem(409, "应用依赖缺失或形成循环 "+id)
	}
	visiting[id] = true
	defer delete(visiting, id)
	for _, dep := range appDefinitions[i].Requires {
		if e := enableAppChain(status, dep, visiting); e != nil {
			return e
		}
	}
	status[id] = "enabled"
	return nil
}
