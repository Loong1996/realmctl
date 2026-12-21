package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"realmctl/internal/meter"
	"strconv"
	"strings"
	"sync"

	"realmctl/internal/access"
	"realmctl/internal/console"
	"realmctl/internal/engine"
	"realmctl/internal/firewall"
	"realmctl/internal/integration"
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"realmctl/internal/peers"
	"realmctl/internal/render"
	"realmctl/internal/version"
	"realmctl/internal/web"
	"realmctl/internal/workflow"
)

type Server struct {
	services      localServices
	APIController console.APIController
	sshChecks     sshGate
	feed          eventWindow
	routeHealth   *healthRuntime
	workSignal    chan struct{}
	writes        writeLimiter
	flows         *workflow.DB
	flowWrite     workLocks
	invalidApps   access.Failures
	metrics       *meter.Collector
	alarms        *alarmBook
	fleetCache    fleetCache
	background    sync.Mutex
	checks        chan struct{}
	Engine        *engine.Engine
	Peers         *peers.Manager
	deployments   deploymentQueue
	packages      packageQueue
	apps          *integration.DB
	portal        *appRuntime
}

func New(eng *engine.Engine) *Server {
	s := &Server{
		Engine: eng, apps: integration.Open(eng.DataDir), portal: newAppRuntime(),
		metrics: meter.New(eng.DataDir), alarms: newBook(eng.DataDir), checks: make(chan struct{}, 2),
		feed: eventWindow{epoch: integration.Random(12)}, workSignal: make(chan struct{}, 1),
		flows: workflow.Open(eng.DataDir),
	}
	s.routeHealth = newHealth(s.flows)
	eng.Traffic = s.metrics
	eng.Traffic.Lookup = eng.Lookup
	// The TLS listener has a separate mux. It cannot serve the UI, change
	// pairing settings or forward a second hop to another server.
	operations := http.NewServeMux()
	s.mountOperations(operations, func(fn http.HandlerFunc) http.HandlerFunc { return fn })
	operations.HandleFunc("POST /api/apply-rules", s.commitOnPeer)
	operations.HandleFunc("GET /api/app-receipts/{id}", s.receiptOnPeer)
	s.Peers = peers.New(eng.Store, operations)
	s.deployments.loadUpdate(eng.DataDir)
	return s
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.mountOperators(mux)
	s.mountServices(mux)
	mux.HandleFunc("GET /api/doctor", s.auth(s.doctor))
	mux.HandleFunc("GET /api/doctor/job", s.auth(s.doctor))
	mux.HandleFunc("POST /api/doctor/install", s.auth(s.doctor))
	s.mountApps(mux)
	s.mountWorkflows(mux)
	s.mountAuthorization(mux)
	mux.HandleFunc("GET /api/fleet", s.auth(s.fleet))
	mux.HandleFunc("GET /api/live", s.auth(s.live))
	mux.HandleFunc("GET /api/alerts", s.auth(s.alerts))
	mux.HandleFunc("POST /api/alerts", s.auth(s.alerts))
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/login", s.login)
	s.mountOperations(mux, s.auth)
	s.mountPeers(mux)
	mux.HandleFunc("GET /", web.Serve)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isIntegrationPath(r.URL.Path) {
			s.serveIntegration(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) mountOperations(mux *http.ServeMux, auth func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/overview", auth(s.overview))
	mux.HandleFunc("GET /api/config", auth(s.exportConfig))
	mux.HandleFunc("GET /api/snapshot", auth(s.snapshot))
	mux.HandleFunc("GET /api/traffic", auth(s.trafficSettings))
	mux.HandleFunc("PUT /api/traffic", auth(s.trafficSettings))
	mux.HandleFunc("GET /api/usage/{scope}/{ref}/{side}", auth(s.usageHistory))
	mux.HandleFunc("GET /api/metrics", auth(s.traffic))
	mux.HandleFunc("GET /api/metrics/{id}", auth(s.traffic))
	mux.HandleFunc("POST /api/check", auth(s.checkRule))
	mux.HandleFunc("GET /api/history", auth(s.history))
	mux.HandleFunc("GET /api/history/{id}", auth(s.readArchive))
	mux.HandleFunc("POST /api/changes", auth(s.batch))
	mux.HandleFunc("GET /api/rules", auth(s.listRules))
	mux.HandleFunc("POST /api/rules", auth(s.createRule))
	mux.HandleFunc("PUT /api/rules/{id}", auth(s.updateRule))
	mux.HandleFunc("PATCH /api/rules/{id}", auth(setEnabled(s.Engine.SetRuleEnabled)))
	mux.HandleFunc("DELETE /api/rules/{id}", auth(s.deleteRule))
	mux.HandleFunc("POST /api/targets", auth(s.changeTarget))
	mux.HandleFunc("PUT /api/targets/{host}", auth(s.changeTarget))
	mux.HandleFunc("PATCH /api/targets/{host}", auth(s.changeTarget))
	mux.HandleFunc("DELETE /api/targets/{host}", auth(s.changeTarget))
	mux.HandleFunc("GET /api/allows", auth(s.listAllows))
	mux.HandleFunc("POST /api/allows", auth(s.createAllow))
	mux.HandleFunc("PUT /api/allows/{id}", auth(s.updateAllow))
	mux.HandleFunc("PATCH /api/allows/{id}", auth(setEnabled(s.Engine.SetAllowEnabled)))
	mux.HandleFunc("DELETE /api/allows/{id}", auth(s.deleteAllow))
	mux.HandleFunc("GET /api/events", auth(s.events))
	mux.HandleFunc("GET /api/settings", auth(s.getSettings))
	mux.HandleFunc("PUT /api/settings", auth(s.putSettings))
	mux.HandleFunc("POST /api/sync", auth(s.sync))
	mux.HandleFunc("GET /api/preview", auth(s.preview))
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	w.Header().Set("Cache-Control", "no-store")
	token, form := access.Token(r)
	if form {
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2048))
		if err == nil && json.Unmarshal(raw, &body) == nil {
			token = strings.TrimSpace(body.Token)
		}
	}
	if _, ok := s.identify(token); !ok {
		writeErr(w, http.StatusUnauthorized, "密码不对")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "true"})
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	status := s.Engine.Status()
	actor, remote := peers.Caller(r.Context())
	host, _ := os.Hostname()
	var paths []map[string]any
	live := s.metrics.Snapshot()
	warnings := engine.Warnings(meter.Effective(st, live), status)
	if msg := s.storageWarning(); msg != "" {
		warnings = append(warnings, msg)
	}
	paused := 0
	enabled := 0
	domains := 0
	targets := make(map[string]bool)
	for _, item := range st.Allows {
		if !item.Enabled {
			continue
		}
		if item.Kind == "domain" {
			domains++
		}
	}
	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		enabled++
		if live.Rules[rule.ID].Paused {
			paused++
		} else {
			targets[rule.RemoteHost] = true
		}
		proto := []string{}
		if rule.TCP {
			proto = append(proto, "tcp")
		}
		if rule.UDP {
			proto = append(proto, "udp")
		}
		paths = append(paths, map[string]any{
			"id":          rule.ID,
			"name":        rule.Name,
			"listen":      net.JoinHostPort(rule.ListenAddr, strconv.Itoa(rule.ListenPort)),
			"remote":      net.JoinHostPort(rule.RemoteHost, strconv.Itoa(rule.RemotePort)),
			"tcp":         rule.TCP,
			"udp":         rule.UDP,
			"proto":       strings.Join(proto, "、"),
			"listen_addr": rule.ListenAddr,
			"listen_port": rule.ListenPort,
			"remote_host": rule.RemoteHost,
			"remote_port": rule.RemotePort,
			"target":      st.Targets[rule.RemoteHost],
			"policy":      rule.Policy, "source_ids": rule.SourceIDs,
		})
	}
	if paths == nil {
		paths = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"remote":                  remote,
		"shared":                  remote || len(st.Controllers) > 0,
		"config_revision":         ops.ConfigRevision(st),
		"access_role":             actor.Role,
		"hostname":                host,
		"local_name":              st.LocalName,
		"version":                 version.Current(),
		"listen":                  st.Settings.APIListen,
		"panel_https":             st.Settings.PanelHTTPS,
		"entry_host":              st.Settings.EntryHost,
		"data_dir":                s.Engine.DataDir,
		"realm_bin":               status.RealmBin,
		"realm_bin_ok":            status.RealmBinOK,
		"realm_running":           status.RealmRunning,
		"realm_pid":               status.RealmPID,
		"realm_workers":           status.PortPIDs,
		"reload":                  status.Reload,
		"realm_error":             status.RealmError,
		"firewall_backend":        status.FirewallBackend,
		"firewall_error":          status.FirewallError,
		"last_sync":               status.LastSync,
		"last_resolve":            st.LastResolve,
		"rule_count":              len(st.Rules),
		"allow_count":             len(st.Allows),
		"rule_enabled":            enabled,
		"source_count":            firewall.SourceCount(st),
		"domain_count":            domains,
		"port_count":              enabled - paused,
		"quota_paused":            paused,
		"supports_traffic_policy": true,
		"target_count":            len(targets),
		"can_manage_targets":      true,
		"supports_policy":         true,
		"live":                    live,
		"warnings":                warnings,
		"paths":                   paths,
	})
}

// Toggle inside the store transaction, using the latest fields rather than a
// copy of the entire record from an older browser tab.
func setEnabled[T any](update func(string, bool, ...model.Change) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Enabled *bool `json:"enabled"`
		}
		if err := decode(r, &in); err != nil || in.Enabled == nil {
			writeErr(w, http.StatusBadRequest, "请指定启用或停用")
			return
		}
		item, err := update(r.PathValue("id"), *in.Enabled, attribution(r, "切换启用状态"))
		if err != nil {
			writeChangeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	}
}

func (s *Server) listRules(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	revisions := make(map[string]string, len(st.Rules))
	for _, rule := range st.Rules {
		revisions[rule.ID] = ops.RuleRevision(rule)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rules": st.Rules, "can_patch_enabled": true, "revisions": revisions,
		"targets": ops.Targets(st), "entry_host": st.Settings.EntryHost, "allows": st.Allows, "config_revision": ops.ConfigRevision(st), "supports_policy": true,
	})
}

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) {
	var in ops.RuleIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	rule, err := s.Engine.AddRule(in, attribution(r, "新增转发"))
	if err != nil {
		writeChangeError(w, err)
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
	if !canReplace(w, r) {
		return
	}
	rule, err := s.Engine.UpdateRule(r.PathValue("id"), in, expected(r), attribution(r, "编辑转发"))
	if err != nil {
		writeChangeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) deleteRule(w http.ResponseWriter, r *http.Request) {
	if !canReplace(w, r) {
		return
	}
	if err := s.Engine.DeleteRule(r.PathValue("id"), expected(r), attribution(r, "删除转发")); err != nil {
		writeChangeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) listAllows(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Store.Snapshot()
	revisions := make(map[string]string, len(st.Allows))
	for _, item := range st.Allows {
		revisions[item.ID] = ops.AllowRevision(item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"allows": st.Allows, "can_patch_enabled": true, "revisions": revisions})
}

func (s *Server) createAllow(w http.ResponseWriter, r *http.Request) {
	var in ops.AllowIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	item, err := s.Engine.AddAllow(in, attribution(r, "新增来源"))
	if err != nil {
		writeChangeError(w, err)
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
	if !canReplace(w, r) {
		return
	}
	item, err := s.Engine.UpdateAllow(r.PathValue("id"), in, expected(r), attribution(r, "编辑来源"))
	if err != nil {
		writeChangeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) deleteAllow(w http.ResponseWriter, r *http.Request) {
	if !canReplace(w, r) {
		return
	}
	if err := s.Engine.DeleteAllow(r.PathValue("id"), expected(r), attribution(r, "删除来源")); err != nil {
		writeChangeError(w, err)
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
		"entry_host":         cfg.EntryHost,
		"legacy_entry_hosts": ops.LegacyEntryHosts(st),
		"revision":           ops.SettingsRevision(st),
		"api_listen":         cfg.APIListen,
		"panel_https":        cfg.PanelHTTPS,
		"metering":           cfg.Metering,
		"monitor":            cfg.Monitor,
		"token_set":          cfg.Token != "",
		"realm_bin":          cfg.RealmBin,
		"reload_mode":        cfg.ReloadMode,
		"log_level":          cfg.LogLevel,
		"dns_interval_sec":   cfg.DNSIntervalSec,
		"nameservers":        cfg.Nameservers,
		"firewall":           cfg.Firewall,
		"tcp_timeout":        cfg.TCPTimeout,
		"udp_timeout":        cfg.UDPTimeout,
	})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var in ops.SettingsIn
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请求读不懂")
		return
	}
	_, remote := peers.Caller(r.Context())
	if (remote || operator(r).ID != "owner") && (in.Token != nil || in.RealmBin != nil || in.ReloadMode != nil) {
		writeErr(w, 403, "仅本机所有者可修改控制令牌、更新模式和执行程序路径")
		return
	}
	if (remote || !operator(r).admin()) && (in.Monitor != nil || in.Metering != nil || in.PanelHTTPS != nil || in.APIListen != nil || in.Firewall != nil) {
		writeErr(w, http.StatusForbidden, "面板、程序路径、控制令牌和防火墙模式只能在被控端本机修改")
		return
	}
	if !canReplace(w, r) {
		return
	}
	restart, err := s.Engine.UpdateSettings(in, expected(r), attribution(r, "编辑设置"))
	if err != nil {
		writeChangeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "restart_listen": restart})
}

func (s *Server) sync(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.Engine.ForceSync(r.Context()))
}

func (s *Server) preview(w http.ResponseWriter, r *http.Request) {
	st := meter.Effective(s.Engine.Store.Snapshot(), s.metrics.Snapshot())
	plan := firewall.Build(st)
	writeJSON(w, http.StatusOK, map[string]string{
		"backend":  firewall.NormalizeBackend(st.Settings.Firewall),
		"toml":     render.Toml(st, "stdout"),
		"nft":      plan.NFT(),
		"iptables": plan.LocalIPTablesScript(),
	})
}

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		who, ok := s.identify(bearer(r))
		if !ok {
			writeErr(w, http.StatusUnauthorized, "登录凭据无效或已撤销")
			return
		}
		if !who.permits(r) {
			writeErr(w, http.StatusForbidden, "当前账号没有此操作或服务器的权限")
			return
		}
		ctx := context.WithValue(r.Context(), accountKey{}, who)
		ctx = peers.WithOperator(ctx, who.Name)
		r = r.WithContext(ctx)
		if r.Method != "GET" && r.Method != "HEAD" {
			s.auditAction(w, r, next)
			return
		}
		next(w, r)
	}
}

func bearer(r *http.Request) string {
	token, _ := access.Token(r)
	return token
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

func canReplace(w http.ResponseWriter, r *http.Request) bool {
	if _, remote := peers.Caller(r.Context()); remote && expected(r) == "" {
		writeErr(w, http.StatusPreconditionRequired, "缺少配置版本，请刷新后重新提交。")
		return false
	}
	return true
}

func expected(r *http.Request) string {
	tag := r.Header.Get("If-Match")
	if len(tag) >= 3 && tag[0] == '"' && tag[len(tag)-1] == '"' {
		return tag[1 : len(tag)-1]
	}
	return tag
}

func writeChangeError(w http.ResponseWriter, err error) {
	if errors.Is(err, ops.ErrConflict) {
		writeErr(w, http.StatusPreconditionFailed, err.Error())
		return
	}
	writeErr(w, http.StatusBadRequest, err.Error())
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}
