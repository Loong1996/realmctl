package engine

import (
	"runtime"

	"realmctl/internal/model"
	"realmctl/internal/render"
	"realmctl/internal/supervise"
)

// Reload describes worker changes, not desired rule edits. Changing metadata
// or reordering a list must never move the underlying sockets.
type Reload struct {
	AutoLimit int    `json:"auto_limit,omitempty"`
	Mode      string `json:"mode"`
	Workers   int    `json:"workers"`
	Started   int    `json:"started"`
	Stopped   int    `json:"stopped"`
	Kept      int    `json:"kept"`
	Failed    []int  `json:"failed_ports,omitempty"`
}

const autoPortLimit = 64

func (e *Engine) reloadMode(st model.State) string {
	if runtime.GOOS != "linux" || st.Settings.ReloadMode == "single" {
		e.memo.autoSingle = false
		return "single"
	}
	if st.Settings.ReloadMode == "ports" {
		e.memo.autoSingle = false
		return "ports"
	}
	// Bound unattended process growth. Switching back and forth across the
	// limit on every edit or quota transition would repeatedly drop sockets.
	active := 0
	for _, r := range st.Rules {
		if r.Enabled {
			active++
		}
	}
	if active > autoPortLimit {
		e.memo.autoSingle = true
	} else if active == 0 {
		e.memo.autoSingle = false
	}
	if e.memo.autoSingle {
		return "single"
	}
	return "ports"
}

func portUnits(st model.State, bin string) []supervise.Unit {
	out := make([]supervise.Unit, 0, len(st.Rules))
	for _, rule := range st.Rules {
		if !rule.Enabled {
			continue
		}
		one := model.State{Settings: st.Settings, Rules: []model.Rule{rule}}
		config := render.Toml(one, "stdout")
		out = append(out, supervise.Unit{Port: rule.ListenPort, TCP: rule.TCP, UDP: rule.UDP, Config: config, Signature: shortHash(bin + "\n" + config)})
	}
	return out
}

func (s Status) processes() []int {
	if len(s.PIDs) != 0 {
		return s.PIDs
	}
	if s.RealmPID > 0 {
		return []int{s.RealmPID}
	}
	return nil
}

// Stop only newly capped listeners before touching config or the firewall.
// If the previous generation used a monolithic process it must be stopped.
func (e *Engine) stopCapped(st model.State, next map[string]bool) int {
	var stop []int
	for _, r := range st.Rules {
		if next[r.ID] && (!e.suspended[r.ID] || e.status.PortPIDs[r.ListenPort] > 0) {
			stop = append(stop, r.ListenPort)
		}
	}
	if len(stop) == 0 {
		return 0
	}
	if p, ok := e.Runner.(interface{ StopPorts([]int) bool }); ok && p.StopPorts(stop) {
		n := 0
		for _, port := range stop {
			if e.status.PortPIDs[port] > 0 {
				n++
			}
		}
		return n
	}
	e.reconcile(supervise.RunSpec{})
	e.memo.realmSig = ""
	return 1
}
