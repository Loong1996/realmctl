package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"sync"
	"time"

	"realmctl/internal/console"
	"realmctl/internal/install"
	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/paths"
	"realmctl/internal/version"
)

type localServices struct {
	sync.Mutex
	pending   string
	lastError string
}

func (s *Server) mountServices(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/services", s.auth(s.serviceOverview))
	mux.HandleFunc("GET /api/services/api", s.auth(s.listenerStatus))
	mux.HandleFunc("PUT /api/services/api", s.auth(s.saveListener))
	mux.HandleFunc("POST /api/services/api/cancel", s.auth(s.cancelOrder))
	mux.HandleFunc("PUT /api/services/web", s.auth(s.saveWeb))
	mux.HandleFunc("POST /api/services/panel/{action}", s.auth(s.controlPanel))
}

func (s *Server) serviceOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	core, panel := install.UnitStatus(ctx, false), install.UnitStatus(ctx, true)
	web := console.PanelConfig(s.Engine.Store.Snapshot())
	info := console.ListenerStatus{Revision: console.Revision(console.Listener{}), Problem: "当前运行环境未提供独立监听控制"}
	if s.APIController != nil {
		info = s.APIController.Status()
	}
	s.services.Lock()
	pending, problem := s.services.pending, s.services.lastError
	s.services.Unlock()
	writeJSON(w, 200, map[string]any{
		"version": version.Current(), "core": core, "core_online": true, "control": model.ControlListen,
		"panel": panel, "web": web, "web_revision": console.Revision(web), "api": info,
		"pending": pending, "problem": problem, "can_control": panel.Systemd && os.Geteuid() == 0,
	})
}
func (s *Server) serviceRecord(action string, status int) {
	_ = s.apps.Record(integration.Audit{Subject: "owner", Action: "services." + action, Code: status})
}

// A lightweight owner-only status path for polling orders. Avoid probing
// systemd or examining the rest of the control plane on every poll.
func (s *Server) listenerStatus(w http.ResponseWriter, r *http.Request) {
	if s.APIController == nil {
		writeErr(w, 503, "当前运行环境未提供独立监听控制")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, s.APIController.Status())
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Revision string `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}
	if appBody(r, &req, 1024) != 0 || req.Revision == "" || !req.Confirm {
		writeErr(w, 400, "请确认取消证书申请")
		return
	}
	if s.APIController == nil {
		writeErr(w, 503, "当前运行环境未提供独立监听控制")
		return
	}
	status, err := s.APIController.Cancel(req.Revision)
	if err != nil {
		s.serviceRecord("api.cancel", 412)
		writeErr(w, 412, err.Error())
		return
	}
	s.serviceRecord("api.cancel", 200)
	writeJSON(w, 200, status)
}

func (s *Server) saveListener(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config   console.Listener `json:"config"`
		Revision string           `json:"revision"`
		Confirm  bool             `json:"confirm"`
	}
	if appBody(r, &req, 16384) != 0 || !req.Confirm || req.Revision == "" {
		writeErr(w, 400, "请核对第三方监听配置并确认")
		return
	}
	if s.APIController == nil {
		writeErr(w, 503, "请更新管理端并检查服务启动选项")
		return
	}
	out, err := s.APIController.Apply(req.Config, req.Revision)
	if err != nil {
		code := 400
		if errors.Is(err, console.ErrChanged) {
			code = 412
		}
		s.serviceRecord("api.configure", code)
		writeErr(w, code, err.Error())
		return
	}
	if out.Pending != nil {
		s.serviceRecord("api.request_certificate", http.StatusAccepted)
		writeJSON(w, http.StatusAccepted, out)
		return
	}
	s.serviceRecord("api.configure", 200)
	writeJSON(w, 200, out)
}

func (s *Server) saveWeb(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Config   console.Web `json:"config"`
		Revision string      `json:"revision"`
		Confirm  bool        `json:"confirm"`
	}
	if appBody(r, &req, 16384) != 0 || !req.Confirm || req.Revision == "" {
		writeErr(w, 400, "请核对面板设置并确认")
		return
	}
	s.services.Lock()
	defer s.services.Unlock()
	if s.services.pending != "" {
		writeErr(w, 409, "请等待面板服务操作完成")
		return
	}
	err := s.Engine.Store.Update(func(st *model.State) error {
		if req.Revision != console.Revision(console.PanelConfig(*st)) {
			return console.ErrChanged
		}
		return req.Config.Apply(st)
	})
	if err != nil {
		code := 400
		if errors.Is(err, console.ErrChanged) {
			code = 412
		}
		writeErr(w, code, err.Error())
		return
	}
	s.serviceRecord("panel.configure", 200)
	config := console.PanelConfig(s.Engine.Store.Snapshot())
	writeJSON(w, 200, map[string]any{"web": config, "web_revision": console.Revision(config), "restart_required": true})
}

func (s *Server) controlPanel(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	var req struct {
		Revision string `json:"revision"`
		Confirm  bool   `json:"confirm"`
	}
	if !slices.Contains([]string{"install", "start", "restart", "stop", "enable", "disable", "uninstall"}, action) ||
		appBody(r, &req, 2048) != 0 || !req.Confirm || req.Revision == "" {
		writeErr(w, 400, "请核对面板服务操作并确认")
		return
	}
	s.services.Lock()
	defer s.services.Unlock()
	if s.services.pending != "" {
		writeErr(w, 409, "已有面板服务操作正在进行")
		return
	}
	st := s.Engine.Store.Snapshot()
	p := console.PanelConfig(st)
	if req.Revision != console.Revision(p) {
		writeErr(w, 412, "设置已变化，请刷新后重试")
		return
	}
	if !install.SystemdAvailable() || os.Geteuid() != 0 {
		writeErr(w, 409, "服务管理需要 Linux systemd，并以 root 身份运行核心服务")
		return
	}
	if action == "install" || action == "start" || action == "restart" {
		if err := p.Apply(&st); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		if !install.UnitStatus(r.Context(), false).Active {
			writeErr(w, 409, "请先从终端安装并启动 realmctl.service")
			return
		}
	}
	state := install.UnitStatus(r.Context(), true)
	if !state.Managed && (action != "install" || state.Installed) {
		writeErr(w, 409, "请检查常驻面板服务是否由 realmctl 安装")
		return
	}
	exe, err := paths.ExePath()
	if err != nil {
		writeErr(w, 500, "请在本机核对程序位置")
		return
	}
	s.services.pending = action
	s.services.lastError = ""
	s.serviceRecord("panel."+action, 202)
	writeJSON(w, 202, map[string]any{"accepted": true, "action": action})
	// Let the answer reach the browser before the unit receiving it stops.
	time.AfterFunc(900*time.Millisecond, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
		defer cancel()
		err := install.PanelAction(ctx, action, exe, s.Engine.DataDir)
		s.services.Lock()
		defer s.services.Unlock()
		s.services.pending = ""
		code := 200
		if err != nil {
			code = 500
			s.services.lastError = err.Error()
		}
		s.serviceRecord("panel."+action, code)
	})
}
