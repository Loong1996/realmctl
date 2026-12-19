package model

// Config is the explicit, portable subset. A state file contains tokens,
// identities and system paths and must never be used as an export.
type Config struct {
	Format   string            `json:"format"`
	Rules    []Rule            `json:"rules"`
	Targets  map[string]Target `json:"targets,omitempty"`
	Allows   []Allow           `json:"allows"`
	Settings PortableSettings  `json:"settings"`
}
type PortableSettings struct {
	EntryHost      string   `json:"entry_host"`
	Nameservers    []string `json:"nameservers"`
	DNSIntervalSec int      `json:"dns_interval_sec"`
	TCPTimeout     int      `json:"tcp_timeout"`
	UDPTimeout     int      `json:"udp_timeout"`
	LogLevel       string   `json:"log_level"`
}

const ConfigFormat = "realmctl-config-v1"

type Change struct {
	By     string `json:"by"`
	Action string `json:"action"`
}
type VersionRecord struct {
	Change
	ID      string `json:"id"`
	At      string `json:"at"`
	Summary string `json:"summary"`
	Count   int    `json:"count"`
}
type Difference struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type Archive struct {
	VersionRecord
	Document Config       `json:"document"`
	Changes  []Difference `json:"changes"`
}

func Export(st State) Config {
	cfg := st.Settings
	a := make([]Allow, len(st.Allows))
	for i, item := range st.Allows {
		item.Resolved, item.ResolvedAt, item.ResolveError = nil, "", ""
		a[i] = item
	}
	return Config{Format: ConfigFormat, Rules: st.Rules, Targets: st.Targets, Allows: a,
		Settings: PortableSettings{EntryHost: cfg.EntryHost, Nameservers: cfg.Nameservers, DNSIntervalSec: cfg.DNSIntervalSec,
			TCPTimeout: cfg.TCPTimeout, UDPTimeout: cfg.UDPTimeout, LogLevel: cfg.LogLevel}}
}
