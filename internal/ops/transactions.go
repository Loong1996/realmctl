package ops

import (
	"errors"
	"net"
	"reflect"

	"realmctl/internal/model"
)

// ExternalRule deliberately excludes source policies, comments and system
// settings. Replacement preserves the current policy and comment on the target.
type ExternalRule struct {
	Name       string `json:"name"`
	ListenAddr string `json:"listen_addr"`
	ListenPort int    `json:"listen_port"`
	RemoteHost string `json:"remote_host"`
	RemotePort int    `json:"remote_port"`
	TCP        *bool  `json:"tcp"`
	UDP        *bool  `json:"udp"`
	Enabled    *bool  `json:"enabled"`
}
type RuleEdit struct {
	Action string        `json:"action"`
	ID     string        `json:"id,omitempty"`
	Rule   *ExternalRule `json:"rule,omitempty"`
}
type RuleEdits struct {
	Changes []RuleEdit `json:"changes"`
}

var ErrInvalidEdit = errors.New("invalid rule change")
var ErrMissingRule = errors.New("rule not found")

func (b RuleEdits) Valid() bool {
	if len(b.Changes) == 0 || len(b.Changes) > 128 {
		return false
	}
	seen := map[string]bool{}
	for _, e := range b.Changes {
		switch e.Action {
		case "create", "update":
			r := e.Rule
			if r == nil || r.TCP == nil || r.UDP == nil || r.Enabled == nil || r.ListenAddr == "" || r.RemoteHost == "" ||
				!*r.TCP && !*r.UDP || r.ListenPort < 1 || r.ListenPort > 65535 || r.RemotePort < 1 || r.RemotePort > 65535 {
				return false
			}
			if ip := net.ParseIP(r.RemoteHost); ip != nil && (ip.IsUnspecified() || ip.IsMulticast()) {
				return false
			}
		case "enable", "disable", "delete":
			if e.Rule != nil {
				return false
			}
		default:
			return false
		}
		if e.Action == "create" {
			if e.ID != "" {
				return false
			}
		} else {
			if !idPattern.MatchString(e.ID) || seen[e.ID] {
				return false
			}
			seen[e.ID] = true
		}
	}
	return true
}

// ApplyRuleEdits works on a private copy. Remove the previous versions of all
// replaced rules first to allow swapping ports in a single transaction.
func ApplyRuleEdits(st model.State, b RuleEdits, version string) (model.State, []string, int, error) {
	if version == "" || version != ConfigRevision(st) {
		return st, nil, 0, ErrConflict
	}
	if !b.Valid() {
		return st, nil, 0, ErrInvalidEdit
	}
	next := model.Clone(st)
	old := make(map[string]model.Rule, len(st.Rules))
	for _, r := range st.Rules {
		old[r.ID] = r
	}
	removed := map[string]bool{}
	for _, c := range b.Changes {
		if c.Action != "create" && old[c.ID].ID == "" {
			return st, nil, 0, ErrMissingRule
		}
		if c.Action == "update" || c.Action == "delete" {
			removed[c.ID] = true
		}
	}
	next.Rules = nil
	for _, r := range st.Rules {
		if !removed[r.ID] {
			next.Rules = append(next.Rules, r)
		}
	}
	ids := make([]string, 0, len(b.Changes))
	count := 0
	for _, c := range b.Changes {
		var row model.Rule
		var err error
		switch c.Action {
		case "delete":
			ids = append(ids, c.ID)
			count++
			continue
		case "enable", "disable":
			row, err = SetRuleEnabled(&next, c.ID, c.Action == "enable")
		case "create", "update":
			v := c.Rule
			in := RuleIn{Name: v.Name, ListenAddr: v.ListenAddr, ListenPort: v.ListenPort, RemoteHost: v.RemoteHost, RemotePort: v.RemotePort, TCP: v.TCP, UDP: v.UDP, Enabled: v.Enabled}
			if c.Action == "create" {
				row, err = AddRule(&next, in)
				if _, existed := old[row.ID]; existed {
					return st, nil, 0, ErrConflict
				}
			} else {
				prev := old[c.ID]
				in.Remark = prev.Remark
				inheritPreviousPolicy(&in, prev)
				row, err = normalizeRule(&next, in, "")
				row.ID, row.Created = prev.ID, prev.Created
				next.Rules = append(next.Rules, row)
			}
		}
		if err != nil {
			return st, nil, 0, err
		}
		if !reflect.DeepEqual(row, old[row.ID]) {
			count++
		}
		ids = append(ids, row.ID)
	}
	// Keep order stable for unchanged rules and append only new entries.
	byID := make(map[string]model.Rule, len(next.Rules))
	for _, r := range next.Rules {
		byID[r.ID] = r
	}
	next.Rules = make([]model.Rule, 0, len(byID))
	for _, r := range st.Rules {
		if updated, ok := byID[r.ID]; ok {
			next.Rules = append(next.Rules, updated)
		}
	}
	for i, c := range b.Changes {
		if c.Action == "create" {
			next.Rules = append(next.Rules, byID[ids[i]])
		}
	}
	for id := range removed {
		forgetUnusedTarget(&next, old[id].RemoteHost)
	}
	model.Normalize(&next)
	if count == 0 {
		return st, ids, 0, nil
	}
	return next, ids, count, nil
}

// NormalizeExternal uses the same normalization as actual edits without
// assuming the remote server's panel port or source policy. The target
// validates the complete batch again against its current configuration.
func NormalizeExternal(v ExternalRule) (model.Rule, error) {
	if v.TCP == nil || v.UDP == nil || v.Enabled == nil {
		return model.Rule{}, ErrInvalidEdit
	}
	if _, err := BusinessHost(v.RemoteHost); err != nil {
		return model.Rule{}, err
	}
	return normalizeRule(&model.State{}, RuleIn{Name: v.Name, ListenAddr: v.ListenAddr, ListenPort: v.ListenPort, RemoteHost: v.RemoteHost, RemotePort: v.RemotePort, TCP: v.TCP, UDP: v.UDP, Enabled: v.Enabled}, "")
}
func External(r model.Rule) *ExternalRule {
	return &ExternalRule{Name: r.Name, ListenAddr: r.ListenAddr, ListenPort: r.ListenPort, RemoteHost: r.RemoteHost, RemotePort: r.RemotePort, TCP: &r.TCP, UDP: &r.UDP, Enabled: &r.Enabled}
}
