package model

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

const Version = 1

// ControlListen is the loopback API used by the CLI and the panel proxy.
const ControlListen = "127.0.0.1:8687"

// Operator keys are high-entropy machine-generated credentials. Only a
// digest is persisted. No operator data is included in portable exports.
type Operator struct {
	Approve bool     `json:"can_approve,omitempty"`
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Servers []string `json:"servers"`
	Hash    string   `json:"hash,omitempty"`
	Created string   `json:"created"`
}

type State struct {
	Traffic         *TrafficPolicy    `json:"traffic_policy,omitempty"`
	IntegrationPort int               `json:"-"` // reserved by this running daemon only
	APIReceipts     []RuleReceipt     `json:"api_receipts,omitempty"`
	Operators       []Operator        `json:"operators,omitempty"`
	History         []VersionRecord   `json:"history,omitempty"`
	Change          Change            `json:"-"`
	Version         int               `json:"version"`
	Settings        Settings          `json:"settings"`
	Rules           []Rule            `json:"rules"`
	Targets         map[string]Target `json:"targets,omitempty"`
	Allows          []Allow           `json:"allows"`
	Events          []Event           `json:"events"`
	LastResolve     string            `json:"last_resolve"`
	// LocalName belongs to this installation, not to a portable forwarding configuration.
	LocalName   string         `json:"local_name,omitempty"`
	Servers     []LinkedServer `json:"servers,omitempty"`
	Callbacks   []LinkedServer `json:"callbacks,omitempty"`
	Controllers []Controller   `json:"controllers,omitempty"`
}

// Links are directional. The controller stores the peer's public certificate.
// The managed host stores the pinned identity and permission of each caller.
type LinkedServer struct {
	SSHSession  bool   `json:"ssh_session,omitempty"`
	SSH         string `json:"ssh,omitempty"`
	Reverse     bool   `json:"reverse,omitempty"`
	Group       string `json:"group,omitempty"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Address     string `json:"address"`
	Role        string `json:"role"`
	Certificate []byte `json:"certificate"`
	Created     string `json:"created"`
}

type Controller struct {
	Reverse bool   `json:"reverse,omitempty"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Created string `json:"created"`
}

type Settings struct {
	PanelCert  string `json:"panel_cert,omitempty"`
	PanelKey   string `json:"panel_key,omitempty"`
	PanelName  string `json:"panel_tls_name,omitempty"`
	ReloadMode string `json:"reload_mode,omitempty"`
	Monitor    bool   `json:"monitor,omitempty"`
	Metering   bool   `json:"metering,omitempty"`
	PanelHTTPS bool   `json:"panel_https,omitempty"`
	// EntryHost is used in the panel only. It never changes the bind address.
	EntryHost      string   `json:"entry_host,omitempty"`
	PeerListen     string   `json:"peer_listen,omitempty"`
	APIListen      string   `json:"api_listen"`
	Token          string   `json:"token"`
	RealmBin       string   `json:"realm_bin"`
	LogLevel       string   `json:"log_level"`
	DNSIntervalSec int      `json:"dns_interval_sec"`
	Nameservers    []string `json:"nameservers"`
	NameserversSet bool     `json:"nameservers_set,omitempty"`
	Firewall       string   `json:"firewall"`
	TCPTimeout     int      `json:"tcp_timeout"`
	UDPTimeout     int      `json:"udp_timeout"`
}

// Target stores optional settings shared by all rules with the same canonical
// RemoteHost. Rules remain the source of truth for membership and ports.
type Target struct {
	Name string `json:"name,omitempty"`
	// Older panels stored a different address per destination. Keep these
	// only while the owner has not chosen a common address.
	EntryHost string `json:"entry_host,omitempty"`
}

type Rule struct {
	Policy     string   `json:"policy,omitempty"`
	SourceIDs  []string `json:"source_ids,omitempty"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Enabled    bool     `json:"enabled"`
	ListenAddr string   `json:"listen_addr"`
	ListenPort int      `json:"listen_port"`
	RemoteHost string   `json:"remote_host"`
	RemotePort int      `json:"remote_port"`
	TCP        bool     `json:"tcp"`
	UDP        bool     `json:"udp"`
	Remark     string   `json:"remark"`
	Created    string   `json:"created"`
}

type Allow struct {
	Scoped       bool     `json:"scoped,omitempty"`
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	Value        string   `json:"value"`
	Enabled      bool     `json:"enabled"`
	Remark       string   `json:"remark"`
	Resolved     []string `json:"resolved"`
	ResolvedAt   string   `json:"resolved_at"`
	ResolveError string   `json:"resolve_error"`
	Created      string   `json:"created"`
}

type Event struct {
	Time  string `json:"time"`
	Level string `json:"level"`
	Msg   string `json:"msg"`
}

func DefaultSettings() Settings {
	return Settings{
		APIListen:      "127.0.0.1:8686",
		LogLevel:       "warn",
		ReloadMode:     "auto",
		DNSIntervalSec: 60,
		Nameservers:    []string{"119.29.29.29", "223.5.5.5"},
		Firewall:       "auto",
		TCPTimeout:     300,
		UDPTimeout:     60,
	}
}

func NewState() State {
	st := State{
		Version:  Version,
		Settings: DefaultSettings(),
		Rules:    []Rule{},
		Allows:   []Allow{},
		Events:   []Event{},
	}
	st.Settings.Token = NewToken()
	return st
}

func NewToken() string {
	buf := make([]byte, 18)
	if _, err := rand.Read(buf); err != nil {
		panic("secure randomness unavailable")
	}
	return hex.EncodeToString(buf)
}

func NewID() string {
	var buf [4]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))[:8]
	}
	return hex.EncodeToString(buf[:])
}

func Stamp(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func AddEvent(st *State, level, msg string) {
	st.Events = append(st.Events, Event{Time: Stamp(time.Now()), Level: level, Msg: msg})
	if len(st.Events) > 300 {
		st.Events = append([]Event(nil), st.Events[len(st.Events)-300:]...)
	}
}

func Normalize(st *State) {
	if st.Version == 0 {
		st.Version = Version
	}
	def := DefaultSettings()
	if st.Settings.APIListen == "" {
		st.Settings.APIListen = def.APIListen
	}
	if st.Settings.Token == "" {
		st.Settings.Token = NewToken()
	}
	if st.Settings.ReloadMode == "" {
		st.Settings.ReloadMode = def.ReloadMode
	}
	if st.Settings.LogLevel == "" {
		st.Settings.LogLevel = def.LogLevel
	}
	if st.Settings.DNSIntervalSec == 0 {
		st.Settings.DNSIntervalSec = def.DNSIntervalSec
	}
	if len(st.Settings.Nameservers) == 0 || (!st.Settings.NameserversSet && legacyPublicDNS(st.Settings.Nameservers)) {
		st.Settings.Nameservers = append([]string(nil), def.Nameservers...)
	}
	if st.Settings.Firewall == "" {
		st.Settings.Firewall = def.Firewall
	}
	if st.Settings.TCPTimeout == 0 {
		st.Settings.TCPTimeout = def.TCPTimeout
	}
	if st.Settings.UDPTimeout == 0 {
		st.Settings.UDPTimeout = def.UDPTimeout
	}
	if st.Rules == nil {
		st.Rules = []Rule{}
	}
	if st.Allows == nil {
		st.Allows = []Allow{}
	}
	if st.Events == nil {
		st.Events = []Event{}
	}
	st.mergeEntryHosts()
	for i := range st.Allows {
		if st.Allows[i].Resolved == nil {
			st.Allows[i].Resolved = []string{}
		}
	}
}

// Promote a legacy address only if every destination explicitly used it.
// A missing address counts as different: never guess where a client connects.
func (st *State) mergeEntryHosts() {
	if len(st.Targets) == 0 || len(st.Rules) == 0 || st.Settings.EntryHost != "" {
		return
	}
	host := st.Targets[st.Rules[0].RemoteHost].EntryHost
	if host == "" {
		return
	}
	for _, r := range st.Rules {
		if st.Targets[r.RemoteHost].EntryHost != host {
			return
		}
	}
	st.SetEntryHost(host)
}

// SetEntryHost also handles an explicit clear. Remove obsolete per-target
// values so a later edit or a restart cannot bring them back.
func (st *State) SetEntryHost(host string) {
	st.Settings.EntryHost = host
	for key, target := range st.Targets {
		if target.EntryHost == "" {
			continue
		}
		target.EntryHost = ""
		if target == (Target{}) {
			delete(st.Targets, key)
		} else {
			st.Targets[key] = target
		}
	}
}

// Only migrate the old defaults. A custom port or an explicit selection through
// the CLI/panel must survive subsequent snapshots and service restarts.
func legacyPublicDNS(in []string) bool {
	return len(in) == 2 &&
		strings.TrimSuffix(strings.TrimSpace(in[0]), ":53") == "1.1.1.1" &&
		strings.TrimSuffix(strings.TrimSpace(in[1]), ":53") == "8.8.8.8"
}

func Clone(st State) State {
	raw, err := json.Marshal(st)
	if err != nil {
		return st
	}
	var out State
	if err := json.Unmarshal(raw, &out); err != nil {
		return st
	}
	out.IntegrationPort = st.IntegrationPort
	Normalize(&out)
	return out
}
