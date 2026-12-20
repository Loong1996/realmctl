package api

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"realmctl/internal/integration"
	"realmctl/internal/sshlink"
)

// This handler is only mounted on the owner's management mux. In particular
// it must never accept a caller-specified command, file path or SSH option.
func (s *Server) manageSSHHost(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可维护 SSH 主机")
		return
	}
	var in struct {
		Revision string             `json:"revision"`
		Confirm  bool               `json:"confirm"`
		Target   string             `json:"target"`
		Replace  bool               `json:"replace"`
		Profile  sshlink.Profile    `json:"profile"`
		Secret   sshlink.Credential `json:"credential"`
	}
	if code := appBody(r, &in, 48<<10); code != 0 || !in.Confirm || in.Revision == "" {
		if code == 0 {
			code = 400
		}
		writeErr(w, code, "请核对 SSH 主机、清单版本与确认信息")
		return
	}
	remove := r.Method == http.MethodDelete
	if remove && (in.Target == "" || in.Replace || in.Profile != (sshlink.Profile{}) || in.Secret != (sshlink.Credential{})) || !remove && in.Target != "" {
		writeErr(w, 400, "SSH 资料格式不正确")
		return
	}
	q := &s.deployments
	q.Lock()
	if q.last != nil && !q.last.Done {
		q.Unlock()
		writeErr(w, 409, "已有安装或升级进行中，请稍后再修改 SSH 清单")
		return
	}
	var err error
	action := "ssh.host.save"
	if remove {
		action = "ssh.host.remove"
		err = sshlink.UpdateInventoryAt(s.Engine.DataDir, []string{in.Target}, true, in.Revision)
	} else {
		err = sshlink.SaveProfile(s.Engine.DataDir, in.Profile, in.Secret, in.Revision, in.Replace)
	}
	if err == nil {
		q.approval = nil
		if q.last != nil && q.last.Preview {
			q.last.CanApply = false
		}
	}
	q.Unlock()
	if err != nil {
		code := 400
		if errors.Is(err, sshlink.ErrChanged) {
			code = 412
		}
		if errors.Is(err, sshlink.ErrDuplicate) {
			code = 409
		}
		writeErr(w, code, err.Error())
		return
	}
	s.Peers.ResetSSHPools()
	for _, p := range s.Engine.Store.Snapshot().Servers {
		if p.SSH != "" {
			s.fleetCache.invalidate(p.ID)
		}
	}
	_ = s.apps.Record(integration.Audit{Subject: "owner", Action: action, Code: 200})
	s.sshInventory(w, r)
}

func (s *Server) sshHandshake(w http.ResponseWriter, r *http.Request) {
	if operator(r).ID != "owner" {
		writeErr(w, 403, "仅本机所有者可检查 SSH 主机")
		return
	}
	if !s.sshChecks.take() {
		w.Header().Set("Retry-After", "10")
		writeErr(w, 429, "检查过于频繁，请稍后再试")
		return
	}
	defer s.sshChecks.release()
	var in struct {
		Revision string `json:"revision"`
		Target   string `json:"target"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		Via      string `json:"via"`
	}
	if appBody(r, &in, 4096) != 0 || in.Revision == "" {
		writeErr(w, 400, "请指定主机和清单版本")
		return
	}
	verify := r.URL.Path == "/api/ssh/fingerprint"
	if verify && (in.Target != "" || in.Host == "") || !verify && (in.Target == "" || in.Host != "" || in.Port != 0 || in.Via != "") {
		writeErr(w, 400, "请选择一个有效的 SSH 目标")
		return
	}
	action := "ssh.login.test"
	var result any = map[string]bool{"ok": true}
	var err error
	ctx := sshlink.PinInventory(r.Context(), in.Revision)
	if verify {
		action = "ssh.fingerprint"
		result, err = sshlink.Fingerprint(ctx, s.Engine.DataDir, in.Host, in.Port, in.Via)
	} else {
		err = sshlink.TestLogin(ctx, s.Engine.DataDir, in.Target)
	}
	code := 200
	if err != nil {
		code = 400
	}
	if errors.Is(err, sshlink.ErrChanged) {
		code = 412
	}
	_ = s.apps.Record(integration.Audit{Subject: "owner", Action: action, Code: code})
	if err != nil {
		writeErr(w, code, err.Error())
		return
	}
	writeJSON(w, 200, result)
}

type sshGate struct {
	sync.Mutex
	since          time.Time
	total, running int
}

func (g *sshGate) take() bool {
	g.Lock()
	defer g.Unlock()
	now := time.Now()
	if now.Sub(g.since) >= time.Minute {
		g.since = now
		g.total = 0
	}
	if g.running >= 2 || g.total >= 24 {
		return false
	}
	g.running++
	g.total++
	return true
}
func (g *sshGate) release() { g.Lock(); g.running--; g.Unlock() }
