package api

import (
	"net/http"
	"strings"
)

func (s *Server) mountPeers(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/ssh/hosts", s.auth(s.manageSSHHost))
	mux.HandleFunc("DELETE /api/ssh/hosts", s.auth(s.manageSSHHost))
	mux.HandleFunc("POST /api/ssh/fingerprint", s.auth(s.sshHandshake))
	mux.HandleFunc("POST /api/ssh/test", s.auth(s.sshHandshake))
	mux.HandleFunc("GET /api/ssh", s.auth(s.sshInventory))
	mux.HandleFunc("PUT /api/ssh/jump", s.auth(s.setJump))
	mux.HandleFunc("POST /api/ssh/jobs", s.auth(s.startInstall))
	mux.HandleFunc("GET /api/ssh/jobs/{id}", s.auth(s.installStatus))
	mux.HandleFunc("POST /api/ssh/updates", s.auth(s.previewUpdate))
	mux.HandleFunc("GET /api/ssh/updates", s.auth(s.lastUpdate))
	mux.HandleFunc("POST /api/ssh/updates/{id}", s.auth(s.applyUpdate))
	mux.HandleFunc("POST /api/ssh/updates/{id}/refresh", s.auth(s.refreshUpdate))
	mux.HandleFunc("PUT /api/peers/servers/{id}/group", s.auth(s.groupServer))
	mux.HandleFunc("GET /api/peers", s.auth(s.directory))
	mux.HandleFunc("PUT /api/peers/name", s.auth(s.setLocalName))
	mux.HandleFunc("PUT /api/peers/listen", s.auth(s.peerListen))
	mux.HandleFunc("POST /api/peers/reverse", s.auth(s.reversePair))
	mux.HandleFunc("POST /api/peers/receive", s.auth(s.receive))
	mux.HandleFunc("POST /api/peers/invites", s.auth(s.invite))
	mux.HandleFunc("DELETE /api/peers/invites", s.auth(s.cancelInvites))
	mux.HandleFunc("POST /api/peers/servers", s.auth(s.connect))
	mux.HandleFunc("PUT /api/peers/servers/{id}", s.auth(s.editServer))
	mux.HandleFunc("DELETE /api/peers/servers/{id}", s.auth(s.forget))
	mux.HandleFunc("PUT /api/peers/controllers/{id}", s.auth(s.grant))
	mux.HandleFunc("DELETE /api/peers/controllers/{id}", s.auth(s.grant))
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		mux.HandleFunc(method+" /api/peers/servers/{id}/{operation...}", s.auth(s.Peers.Forward))
	}
}

func (s *Server) directory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.visibleDirectory(operator(r)))
}

func (s *Server) setLocalName(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     *string `json:"name"`
		Previous *string `json:"previous"`
	}
	if code := appBody(r, &in, 2048); code != 0 {
		writeErr(w, code, "请检查本机名称和请求格式")
		return
	}
	if in.Name == nil {
		writeErr(w, 400, "请填写本机名称，留空恢复系统主机名")
		return
	}
	if err := s.Peers.SetLocalName(*in.Name, in.Previous); err != nil {
		writeChangeError(w, err)
		return
	}
	s.directory(w, r)
}

func (s *Server) peerListen(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Listen    *string `json:"listen"`
		EnsureSSH bool    `json:"ensure_ssh"`
	}
	if err := decode(r, &body); err != nil || body.Listen == nil {
		writeErr(w, http.StatusBadRequest, "请指定监听地址，关闭时传空字符串")
		return
	}
	var err error
	if body.EnsureSSH {
		if operator(r).ID != "owner" || *body.Listen != "127.0.0.1:8688" {
			writeErr(w, 403, "仅本机所有者可为 SSH 初始化回环管理")
			return
		}
		err = s.Peers.EnsureSSHListener()
	} else {
		err = s.Peers.Listen(strings.TrimSpace(*body.Listen))
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.directory(w, r)
}

func (s *Server) invite(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role    string `json:"role"`
		Address string `json:"address"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请检查连接地址和权限")
		return
	}
	inv, err := s.Peers.Invite(body.Address, body.Role)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, inv)
}

func (s *Server) cancelInvites(w http.ResponseWriter, r *http.Request) {
	s.Peers.CancelInvites()
	s.directory(w, r)
}

func (s *Server) connect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
		Code string `json:"code"`
		SSH  string `json:"ssh"`
	}
	if err := decode(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请检查服务器名称和配对码")
		return
	}
	if body.SSH != "" && operator(r).ID != "owner" {
		writeErr(w, 403, "SSH 主机配对仅限本机面板所有者")
		return
	}
	server, err := s.Peers.ConnectSSH(r.Context(), body.Code, body.Name, body.SSH)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, server)
}

func (s *Server) forget(w http.ResponseWriter, r *http.Request) {
	if err := s.Peers.Forget(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	s.fleetCache.invalidate(r.PathValue("id"))
	s.alarms.retainServers(s.Engine.Store.Snapshot().Servers)
	s.directory(w, r)
}

func (s *Server) grant(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role string `json:"role"`
	}
	if r.Method == http.MethodPut {
		if err := decode(r, &body); err != nil || body.Role == "" {
			writeErr(w, http.StatusBadRequest, "请选择管理权限")
			return
		}
	}
	if err := s.Peers.Controller(r.PathValue("id"), body.Role); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.directory(w, r)
}

func (s *Server) editServer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name    string `json:"name"`
		Address string `json:"address"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "请检查服务器名称和连接地址")
		return
	}
	if err := s.Peers.EditServer(r.Context(), r.PathValue("id"), in.Name, in.Address); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.directory(w, r)
}

func (s *Server) groupServer(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Group *string `json:"group"`
	}
	if err := decode(r, &input); err != nil || input.Group == nil {
		writeErr(w, 400, "请填写分组名称")
		return
	}
	if err := s.Peers.Group(r.PathValue("id"), *input.Group); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.directory(w, r)
}

func (s *Server) receive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Address string `json:"address"`
	}
	if decode(r, &in) != nil {
		writeErr(w, 400, "接收地址无效")
		return
	}
	offer, err := s.Peers.InviteReverse(in.Address)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, offer)
}
func (s *Server) reversePair(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Role, Code string }
	if decode(r, &in) != nil {
		writeErr(w, 400, "请输入接收码和授权范围")
		return
	}
	if err := s.Peers.JoinReverse(r.Context(), in.Code, in.Role, in.Name); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.directory(w, r)
}
