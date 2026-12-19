package meter

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"sort"
	"strconv"

	"realmctl/internal/model"
)

// Each kernel object belongs to one stable accounting identity. Changing the
// listener, target or rule ID starts a new one, even when a port is reused.
type slot struct {
	Rule      string `json:"rule,omitempty"`
	Target    string `json:"target,omitempty"`
	Port      int    `json:"port,omitempty"`
	Upstream  bool   `json:"upstream,omitempty"`
	Family    int    `json:"family"`
	IP        string `json:"ip"`
	Proto     string `json:"proto"`
	MatchPort int    `json:"match_port"`
}
type plan struct {
	slots      map[string]slot
	shared     map[string]bool
	unresolved map[string]bool
	ambiguous  map[string]bool
}

func newPlan() plan {
	return plan{slots: map[string]slot{}, shared: map[string]bool{}, unresolved: map[string]bool{}, ambiguous: map[string]bool{}}
}
func (p plan) add(v slot, created string) {
	raw, _ := json.Marshal(v)
	hash := sha256.Sum256(append(append(raw, 0), created...))
	name := strconv.Itoa(v.MatchPort) + "_" + hex.EncodeToString(hash[:8])
	p.slots[name] = v
}
func sortedKeys[T any](values map[string]T) []string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func buildPlan(rules []model.Rule, names map[string][]string) plan {
	p := newPlan()
	// Duplicate endpoint tuples cannot be attributed to a single listener.
	// Coalesce for the whole server, and for a target only when unambiguous.
	type endpoint struct {
		ip, proto string
		port      int
	}
	dests := map[endpoint]map[string]model.Rule{}
	for _, r := range rules {
		ip := net.ParseIP(r.ListenAddr)
		if !r.Enabled || ip == nil || r.ListenPort < 1 || r.ListenPort > 65535 {
			continue
		}
		ips := names[r.RemoteHost]
		if dst := net.ParseIP(r.RemoteHost); dst != nil {
			ips = []string{dst.String()}
		}
		if len(ips) == 0 {
			p.unresolved[r.ID] = true
		}
		for _, proto := range []string{"tcp", "udp"} {
			if proto == "tcp" && !r.TCP || proto == "udp" && !r.UDP {
				continue
			}
			families := []int{6}
			if ip.To4() != nil {
				families = []int{4}
			} else if ip.IsUnspecified() {
				families = []int{4, 6}
			}
			for _, family := range families {
				v := slot{Rule: r.ID, Target: r.RemoteHost, Port: r.ListenPort, Proto: proto, Family: family, MatchPort: r.ListenPort}
				if !ip.IsUnspecified() {
					v.IP = ip.String()
				}
				p.add(v, r.Created)
			}
			for _, addr := range ips {
				dst := net.ParseIP(addr)
				if dst == nil || dst.IsUnspecified() || dst.IsMulticast() || dst.IsLoopback() || r.RemotePort < 1 || r.RemotePort > 65535 {
					p.unresolved[r.ID] = true
					continue
				}
				t := endpoint{dst.String(), proto, r.RemotePort}
				if dests[t] == nil {
					dests[t] = map[string]model.Rule{}
				}
				dests[t][r.ID] = r
			}
		}
	}
	for e, owners := range dests {
		v := slot{Upstream: true, Proto: e.proto, Family: 6, IP: e.ip, MatchPort: e.port}
		if net.ParseIP(e.ip).To4() != nil {
			v.Family = 4
		}
		var created string
		mixed := false
		for _, id := range sortedKeys(owners) {
			r := owners[id]
			if v.Target != "" && v.Target != r.RemoteHost {
				mixed = true
			}
			v.Target = r.RemoteHost
			if len(owners) == 1 {
				v.Rule = id
				v.Port = r.ListenPort
				created = r.Created
			} else {
				p.shared[id] = true
			}
		}
		if mixed {
			v.Target = ""
			for _, r := range owners {
				p.ambiguous[r.RemoteHost] = true
			}
		}
		p.add(v, created)
	}
	return p
}
