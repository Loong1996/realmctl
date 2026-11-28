package api

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"

	"realmctl/internal/engine"
	"realmctl/internal/firewall"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/render"
	"realmctl/internal/web"
)

type Server struct {
	Engine *engine.Engine
}

func New(eng *engine.Engine) *Server { return &Server{Engine: eng} }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("GET /api/overview", s.auth(s.overview))
	mux.HandleFunc("GET /api/rules", s.auth(s.listRules))
	mux.HandleFunc("POST /api/rules", s.auth(s.createRule))
	mux.HandleFunc("PUT /api/rules/{id}", s.auth(s.updateRule))
	mux.HandleFunc("DELETE /api/rules/{id}", s.auth(s.deleteRule))
	mux.HandleFunc("GET /api/allows", s.auth(s.listAllows))
	mux.HandleFunc("POST /api/allows", s.auth(s.createAllow))
	mux.HandleFunc("PUT /api/allows/{id}", s.auth(s.updateAllow))
	mux.HandleFunc("DELETE /api/allows/{id}", s.auth(s.deleteAllow))
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("GET /api/settings", s.auth(s.getSettings))
	mux.HandleFunc("PUT /api/settings", s.auth(s.putSettings))
	mux.HandleFunc("POST /api/sync", s.auth(s.sync))
	mux.HandleFunc("GET /api/preview", s.auth(s.preview))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /page.css", s.asset)
	mux.HandleFunc("GET /tokens.css", s.asset)
	mux.HandleFunc("GET /base.css", s.asset)
	mux.HandleFunc("GET /", s.page)
	return mux
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	_ = decode(r, &body)
	token := bearer(r)
	if token == "" {
		token = strings.TrimSpace(body.Token)
	}
	if !s.match(token) {
		writeErr(w, http.StatusUnauthorized, "密码不对")
		return
	}
	st := s.Engine.Store.Snapshot()
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true", "role": st.Settings.Role})
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	status := s.Engine.Status()
	host, _ := os.Hostname()
	role := "中转机"
	if st.Settings.Role == "front" {
		role = "前置机"
	}
	var paths []map[string]any
	enabled := 0
	domains := 0
	ports := 0
	for _, item := range st.Allows {
		if !item.Enabled {
			continue
		}
		switch item.Kind {
		case "domain":
			domains++
		case "port":
			ports++
		}
	}
	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		enabled++
		proto := []string{}
		if rule.TCP {
			proto = append(proto, "tcp")
		}
		if rule.UDP {
			proto = append(proto, "udp")
		}
		paths = append(paths, map[string]any{
			"name":   rule.Name,
			"listen": net.JoinHostPort(rule.ListenAddr, strconv.Itoa(rule.ListenPort)),
			"remote": net.JoinHostPort(rule.RemoteHost, strconv.Itoa(rule.RemotePort)),
			"tcp":    rule.TCP,
			"udp":    rule.UDP,
			"proto":  strings.Join(proto, "、"),
		})
	}
	if paths == nil {
		paths = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"role":             st.Settings.Role,
		"role_label":       role,
		"hostname":         host,
		"listen":           st.Settings.APIListen,
		"data_dir":         s.Engine.DataDir,
		"realm_bin":        status.RealmBin,
		"realm_bin_ok":     status.RealmBinOK,
		"realm_running":    status.RealmRunning,
		"realm_pid":        status.RealmPID,
		"realm_error":      status.RealmError,
		"firewall_backend": status.FirewallBackend,
		"firewall_error":   status.FirewallError,
		"last_sync":        status.LastSync,
		"last_resolve":     st.LastResolve,
		"rule_enabled":     enabled,
		"source_count":     firewall.SourceCount(st),
		"domain_count":     domains,
		"port_count":       ports,
		"warnings":         engine.Warnings(st, status),
		"paths":            paths,
	})
}

func (s *Server) listRules(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"rules": s.Engine.Store.Snapshot().Rules})
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) {
	var in ops.RuleIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	rule, err := s.Engine.AddRule(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request) {
	var in ops.RuleIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	rule, err := s.Engine.UpdateRule(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	if err := s.Engine.DeleteRule(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) listAllows(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"allows": s.Engine.Store.Snapshot().Allows})
}

func (s *Server) createAllow(w http.ResponseWriter, r *http.Request) {
	var in ops.AllowIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	item, err := s.Engine.AddAllow(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) updateAllow(w http.ResponseWriter, r *http.Request) {
	var in ops.AllowIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	item, err := s.Engine.UpdateAllow(r.PathValue("id"), in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteAllow(w http.ResponseWriter, r *http.Request) {
	if err := s.Engine.DeleteAllow(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	ev := s.Engine.Store.Snapshot().Events
	out := make([]model.Event, 0, len(ev))
	for i := len(ev) - 1; i >= 0; i-- {
		out = append(out, ev[i])
		if len(out) >= 200 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": out})
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	cfg := st.Settings
	writeJSON(w, http.StatusOK, map[string]any{
		"role":             cfg.Role,
		"api_listen":       cfg.APIListen,
		"token_set":        cfg.Token != "",
		"realm_bin":        cfg.RealmBin,
		"log_level":        cfg.LogLevel,
		"dns_interval_sec": cfg.DNSIntervalSec,
		"nameservers":      cfg.Nameservers,
		"firewall":         cfg.Firewall,
		"tcp_timeout":      cfg.TCPTimeout,
		"udp_timeout":      cfg.UDPTimeout,
	})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in ops.SettingsIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	restart, err := s.Engine.UpdateSettings(in)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_listen": restart})
}

func (s *Server) sync(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Engine.ForceSync(r.Context()))
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	plan := firewall.Build(st)
	writeJSON(w, http.StatusOK, map[string]string{
		"backend":  firewall.NormalizeBackend(st.Settings.Firewall),
		"toml":     render.Toml(st, s.Engine.DataDir+"/realm.log"),
		"nft":      plan.NFT(),
		"iptables": plan.IPTablesScript(true),
	})
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	body, err := web.File("index.html")
	if err != nil {
		http.Error(w, "面板文件缺失", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	body, err := web.File(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.match(bearer(r)) {
			writeErr(w, http.StatusUnauthorized, "密码不对")
			return
		}
		next(w, r)
	}
}

func (s *Server) match(token string) bool {
	want := s.Engine.Store.Snapshot().Settings.Token
	if want == "" || token == "" {
		return false
	}
	if len(token) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(want)) == 1
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if v := r.Header.Get("X-Realmctl-Token"); v != "" {
		return strings.TrimSpace(v)
	}
	return ""
}

func decode(r *http.Request, dest any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(dest); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return nil
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
