package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"realmctl/internal/model"
)

type Alert struct {
	ID      string `json:"id"`
	Server  string `json:"server"`
	Name    string `json:"name"`
	Time    string `json:"time"`
	Message string `json:"message"`
	Level   string `json:"level"`
	Read    bool   `json:"read"`
}
type alarmBook struct {
	mu     sync.Mutex
	path   string
	Items  []Alert           `json:"items"`
	Active map[string]string `json:"active"`
}

func newBook(dir string) *alarmBook {
	b := &alarmBook{path: filepath.Join(dir, "alerts.json")}
	if raw, err := os.ReadFile(b.path); err == nil {
		_ = json.Unmarshal(raw, b)
	}
	if b.Active == nil {
		b.Active = map[string]string{}
	}
	return b
}
func (b *alarmBook) save() {
	raw, err := json.Marshal(b)
	if err != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(b.path), ".alerts-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if e := f.Close(); e == nil && err == nil {
		_ = os.Rename(f.Name(), b.path)
	}
}
func problem(s fleetNode) string {
	switch {
	case !s.Online:
		return "管理连接异常 · " + s.Error
	case s.FirewallError != "":
		return "防火墙同步失败 · " + s.FirewallError
	case s.RealmError != "":
		return "realm 异常 · " + s.RealmError
	}
	if s.Sync == "" {
		return ""
	}
	for _, r := range s.Rules {
		if !r.Enabled || s.Live.Rules[r.ID].Paused {
			continue
		}
		if !s.RealmRunning {
			return "有已启用的转发，但 realm 未运行"
		}
		if s.Live.Rules[r.ID].Listen == "missing" {
			return "未检测到实际监听 · " + r.Name
		}
	}
	if s.Live.Problem != "" {
		return s.Live.Problem
	}
	return ""
}
func (b *alarmBook) observe(nodes []fleetNode) {
	b.mu.Lock()
	defer b.mu.Unlock()
	changed := false
	for _, n := range nodes {
		if n.Online {
			storageKey := n.ID + "/storage"
			if b.Active[storageKey] != n.StorageWarning {
				changed = true
				level, msg := "warning", n.StorageWarning
				if msg == "" {
					delete(b.Active, storageKey)
					level, msg = "info", "存储状态已恢复"
				} else {
					b.Active[storageKey] = msg
				}
				b.Items = append(b.Items, Alert{ID: model.NewID(), Server: n.ID, Name: n.Name, Time: model.Stamp(time.Now()), Level: level, Message: msg})
			}
			prefix := n.ID + "/quota/"
			current := map[string]string{}
			for _, q := range n.Live.Quotas {
				if msg := q.Message(); msg != "" {
					key := prefix + q.Key()
					current[key] = msg
					if b.Active[key] != msg {
						changed = true
						level := "warning"
						if q.Status == "exceeded" {
							level = "error"
						}
						b.Active[key] = msg
						b.Items = append(b.Items, Alert{ID: model.NewID(), Server: n.ID, Name: n.Name, Time: model.Stamp(time.Now()), Message: msg, Level: level})
					}
				}
			}
			for key, msg := range b.Active {
				if strings.HasPrefix(key, prefix) && current[key] == "" {
					changed = true
					delete(b.Active, key)
					b.Items = append(b.Items, Alert{ID: model.NewID(), Server: n.ID, Name: n.Name, Time: model.Stamp(time.Now()), Message: "配额告警解除 · " + msg, Level: "info"})
				}
			}
		}
		msg := problem(n)
		if b.Active[n.ID] == msg {
			continue
		}
		changed = true
		level := "error"
		if msg == "" {
			delete(b.Active, n.ID)
			msg = "已恢复正常"
			level = "info"
		} else {
			b.Active[n.ID] = msg
		}
		b.Items = append(b.Items, Alert{ID: model.NewID(), Server: n.ID, Name: n.Name, Time: model.Stamp(time.Now()), Message: msg, Level: level})
	}
	if changed {
		if len(b.Items) > 250 {
			b.Items = b.Items[len(b.Items)-250:]
		}
		b.save()
	}
}

// Called with the complete local directory, never an operator-filtered
// view or partial sample. Keep historical entries even after unpairing.
func (b *alarmBook) retainServers(servers []model.LinkedServer) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.Active) == 0 {
		return
	}
	keep := map[string]bool{"local": true}
	for _, srv := range servers {
		keep[srv.ID] = true
	}
	changed := false
	for key := range b.Active {
		id, _, _ := strings.Cut(key, "/")
		if !keep[id] {
			delete(b.Active, key)
			changed = true
		}
	}
	if changed {
		b.save()
	}
}

func (b *alarmBook) list(a account) []Alert {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := []Alert{}
	for i := len(b.Items) - 1; i >= 0; i-- {
		if a.sees(b.Items[i].Server) {
			out = append(out, b.Items[i])
		}
	}
	return out
}
func (s *Server) alerts(w http.ResponseWriter, r *http.Request) {
	b := s.alarms
	if r.Method == "POST" {
		var in struct {
			IDs []string `json:"ids"`
		}
		if readTargetBody(w, r, &in) != nil || len(in.IDs) == 0 {
			writeErr(w, 400, "请选择要标为已读的告警")
			return
		}
		want := map[string]bool{}
		for _, id := range in.IDs {
			want[id] = true
		}
		b.mu.Lock()
		for i, item := range b.Items {
			if want[item.ID] && operator(r).sees(item.Server) {
				b.Items[i].Read = true
			}
		}
		b.save()
		b.mu.Unlock()
	}
	writeJSON(w, 200, map[string]any{"alerts": b.list(operator(r))})
}
