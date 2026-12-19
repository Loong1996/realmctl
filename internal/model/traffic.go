package model

// TrafficPolicy is machine-specific. Credentials, quotas and usage must not
// propagate when a forwarding document is copied or restored on another node.
type TrafficPolicy struct {
	Backend        string   `json:"backend"`
	Interfaces     []string `json:"interfaces,omitempty"`
	ExcludeVirtual bool     `json:"exclude_virtual"`
	Quotas         []Quota  `json:"quotas"`
}

// A port cap follows the numeric port. A target cap follows the canonical
// host and includes all mappings to it, including subsequently added ones.
type Quota struct {
	Scope     string `json:"scope"`
	Ref       string `json:"ref,omitempty"`
	Side      string `json:"side"`
	Direction string `json:"direction"`
	Bytes     uint64 `json:"bytes"`
	ResetDay  int    `json:"reset_day"`
	Warn      int    `json:"warn_percent"`
	Action    string `json:"action"`
}

func (s State) TrafficConfig() TrafficPolicy {
	var p TrafficPolicy
	if s.Traffic != nil {
		p = *s.Traffic
	}
	if p.Backend == "" {
		p.Backend = "auto"
	}
	if p.Quotas == nil {
		p.Quotas = []Quota{}
	}
	return p
}

// Key identifies one independently editable policy within a server.
func (q Quota) Key() string { return q.Scope + "/" + q.Ref + "/" + q.Side + "/" + q.Direction }
