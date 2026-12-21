package api

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"realmctl/internal/model"
	"realmctl/internal/peers"
)

type accountKey struct{}
type account struct{ model.Operator }

func (s *Server) mountOperators(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", s.auth(func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, operator(r).Operator) }))
	mux.HandleFunc("GET /api/users", s.auth(s.accounts))
	mux.HandleFunc("POST /api/users", s.auth(s.editAccount))
	mux.HandleFunc("PUT /api/users/{id}", s.auth(s.editAccount))
	mux.HandleFunc("POST /api/users/{id}/rotate", s.auth(s.editAccount))
	mux.HandleFunc("DELETE /api/users/{id}", s.auth(s.editAccount))
}
func operator(r *http.Request) account {
	a, _ := r.Context().Value(accountKey{}).(account)
	return a
}
func (a account) admin() bool { return a.Role == "admin" }
func (a account) sees(id string) bool {
	if a.admin() {
		return true
	}
	if id == "" {
		id = "local"
	}
	for _, grant := range a.Servers {
		if grant == id {
			return true
		}
	}
	return false
}
func (a account) permits(r *http.Request) bool {
	// Only the local owner can start an SSH job. Access to fleet
	// configuration never implies access to the service account's SSH identity.
	if strings.HasPrefix(r.URL.Path, "/api/services") || strings.HasPrefix(r.URL.Path, "/api/ssh") || strings.HasPrefix(r.URL.Path, "/api/doctor") {
		return a.ID == "owner"
	}
	if a.admin() {
		return true
	}
	if strings.HasPrefix(r.URL.Path, "/api/work/") {
		return a.Approve && a.Role == "manage" && (r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/work/requests") || r.Method == "POST" && r.URL.Path == "/api/work/review")
	}
	if r.URL.Path == "/api/authorizations" || r.URL.Path == "/api/authorizations/approve" || r.URL.Path == "/api/authorizations/deny" || r.URL.Path == "/api/authorizations/disconnect" {
		return true
	}
	get := r.Method == "GET" || r.Method == "HEAD"
	path := r.URL.Path
	if path == "/api/session" || path == "/api/peers" || path == "/api/fleet" || path == "/api/live" || path == "/api/alerts" {
		return get
	}
	if strings.HasPrefix(path, "/api/peers/servers/") {
		if !a.sees(r.PathValue("id")) || r.PathValue("operation") == "" {
			return false
		}
		path = "/api/" + r.PathValue("operation")
	} else if !a.sees("") {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(path, "/api/"), "/")
	if len(parts) == 0 {
		return false
	}
	if get {
		switch parts[0] {
		case "overview", "rules", "allows", "settings", "events", "preview", "history", "metrics", "snapshot", "traffic", "usage":
			return true
		case "config":
			return a.Role == "manage"
		}
		return false
	}
	if a.Role == "read" {
		return false
	}
	if path == "/api/sync" || (r.Method == "PATCH" && len(parts) == 2 && parts[0] == "rules") {
		return true
	}
	if a.Role != "manage" {
		return false
	}
	switch parts[0] {
	case "settings", "rules", "targets", "allows", "changes", "check", "traffic":
		return true
	}
	return false
}
func (s *Server) visibleDirectory(who account) peers.Directory {
	dir := s.Peers.Directory()
	if who.admin() {
		return dir
	}
	clean := peers.Directory{Hostname: "本机", Servers: []peers.ServerView{}, Controllers: []model.Controller{}, Addresses: []string{}}
	if who.sees("") {
		clean.Hostname, clean.LocalName = dir.Hostname, dir.LocalName
	}
	for _, server := range dir.Servers {
		if who.sees(server.ID) {
			if who.Role == "read" {
				server.Role = "read"
			}
			server.SSH = ""
			server.SSHMode = ""
			clean.Servers = append(clean.Servers, server)
		}
	}
	return clean
}
func hashKey(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}
func (s *Server) identify(secret string) (account, bool) {
	if secret == "" || len(secret) > 512 {
		return account{}, false
	}
	st := s.Engine.Store.Snapshot()
	if subtle.ConstantTimeCompare([]byte(st.Settings.Token), []byte(secret)) == 1 {
		return account{model.Operator{ID: "owner", Name: "本机管理员", Role: "admin"}}, true
	}
	if strings.HasPrefix(secret, "rctl_") {
		candidate := hashKey(secret)
		for _, a := range st.Operators {
			if subtle.ConstantTimeCompare([]byte(a.Hash), []byte(candidate)) == 1 {
				a.Hash = ""
				return account{a}, true
			}
		}
	}
	return account{}, false
}
func (s *Server) accounts(w http.ResponseWriter, r *http.Request) {
	all := append([]model.Operator{}, s.Engine.Store.Snapshot().Operators...)
	for i := range all {
		all[i].Hash = ""
	}
	writeJSON(w, 200, map[string]any{"users": all})
}

func (s *Server) editAccount(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name, Role string
		Approve    bool `json:"can_approve"`
		Servers    []string
	}
	id := r.PathValue("id")
	rotate := id != "" && r.Method == "POST"
	if id == operator(r).ID {
		writeErr(w, 400, "请使用其他管理员账号调整当前账号")
		return
	}
	if !rotate && r.Method != "DELETE" {
		if err := readTargetBody(w, r, &input); err != nil {
			writeErr(w, 400, "账号格式错误")
			return
		}
		input.Name = strings.TrimSpace(input.Name)
		if input.Name == "" || len([]rune(input.Name)) > 40 || input.Name == "本机管理员" || strings.IndexFunc(input.Name, unicode.IsControl) >= 0 {
			writeErr(w, 400, "请输入 1 到 40 个字符的账号名")
			return
		}
		switch input.Role {
		case "admin":
			input.Servers = nil
		case "read", "operate", "manage":
			if len(input.Servers) == 0 {
				writeErr(w, 400, "请至少选择一台服务器")
				return
			}
		default:
			writeErr(w, 400, "请选择账号权限")
			return
		}
	}
	var secret string
	if id == "" || rotate {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			writeErr(w, 500, "生成访问码失败")
			return
		}
		secret = "rctl_" + base64.RawURLEncoding.EncodeToString(b[:])
	}
	var out model.Operator
	err := s.Engine.Store.Update(func(st *model.State) error {
		idx := -1
		for i, a := range st.Operators {
			if a.ID == id {
				idx = i
				out = a
			} else if strings.EqualFold(a.Name, input.Name) {
				return errors.New("该账号名已存在")
			}
		}
		if id != "" && idx < 0 {
			return errors.New("账号不存在")
		}
		if id == "" {
			if len(st.Operators) >= 256 {
				return errors.New("已达 256 个本机账号上限")
			}
			out.ID = model.NewToken()
			out.Created = model.Stamp(time.Now())
		}
		if r.Method == "DELETE" {
			st.Operators = append(st.Operators[:idx], st.Operators[idx+1:]...)
		} else {
			if !rotate {
				allowed := map[string]bool{"local": true}
				for _, peer := range st.Servers {
					allowed[peer.ID] = true
				}
				for _, v := range input.Servers {
					if !allowed[v] {
						return errors.New("分配的服务器已移除或重复")
					}
					delete(allowed, v)
				}
				out.Name, out.Role, out.Servers = input.Name, input.Role, input.Servers
				out.Approve = input.Approve && input.Role == "manage"
			}
			if secret != "" {
				out.Hash = hashKey(secret)
			}
			if idx < 0 {
				st.Operators = append(st.Operators, out)
			} else {
				st.Operators[idx] = out
			}
		}
		model.AddEvent(st, "info", fmt.Sprintf("%s · %s 账号 %s（%s）", operator(r).Name, r.Method, out.Name, out.Role))
		return nil
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if id != "" {
		s.clearDelegations(id)
	}
	out.Hash = ""
	writeJSON(w, 200, map[string]any{"user": out, "key": secret})
}

type trackedResponse struct {
	http.ResponseWriter
	status int
}

func (w *trackedResponse) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }
func (s *Server) auditAction(w http.ResponseWriter, r *http.Request, next http.HandlerFunc) {
	// Configuration writes have a versioned diff. Log non-versioned
	// administrative operations by their route, never by request body or token.
	out := &trackedResponse{w, 200}
	next(out, r)
	route := r.URL.Path
	if r.PathValue("operation") != "" {
		// A write (even a response lost in transit) invalidates any cached
		// overview before a user can navigate back to the global search.
		s.fleetCache.invalidate(r.PathValue("id"))
		return
	}
	if !strings.HasPrefix(route, "/api/peers") && route != "/api/ssh/jobs" && route != "/api/settings" && route != "/api/sync" && route != "/api/alerts" {
		return
	}
	if out.status < 200 || out.status >= 300 {
		return
	}
	_ = s.Engine.Store.Update(func(st *model.State) error {
		model.AddEvent(st, "info", operator(r).Name+" · "+r.Method+" "+route)
		return nil
	})
}
