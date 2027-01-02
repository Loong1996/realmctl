package spec

import "time"

const (
	// Until an authenticated controller confirms the wider list, the Node
	// stays within the bounds accepted by v2.3.
	LegacyCapabilityLimit = 64
	MaxNodeCapabilities   = 128
	ExtendedCapabilities  = "extended-capabilities-v1"
	// Administrative display only. This string never authorizes commands.
	NodePermissions = "node-auth-v1-"
	RestartFeature  = "restart-v1"
)

// MenuPreferences only affects navigation in the administrator console.
// A nil list uses the chosen preset. An empty list means all shortcuts were removed.
type MenuPreferences struct {
	UseCase   string   `json:"use_case,omitempty"`
	Favorites []string `json:"favorites"`
}

type State struct {
	EntryVisibility  *EntryVisibility `json:"entry_visibility,omitempty"`
	SitePages        []SiteLink       `json:"site_pages,omitempty"`
	UpdateAvailable  string           `json:"update_available,omitempty"`
	DisabledPages    []string         `json:"disabled_pages,omitempty"`
	HiddenPages      []string         `json:"hidden_pages,omitempty"`
	Menu             *MenuPreferences `json:"menu,omitempty"`
	ExternalDatabase bool             `json:"external_database,omitempty"`
	Version          string           `json:"version"`
	Revision         int64            `json:"revision"`
	Catalog          Catalog          `json:"catalog"`
	Plan             Plan             `json:"plan"`
	Nodes            []NodeStatus     `json:"nodes"`
	Jobs             []Job            `json:"jobs"`
	Usage            []Usage          `json:"usage"`
	History          []History        `json:"history"`
	Fingerprint      string           `json:"fingerprint"`
	Controller       string           `json:"controller"`
	Keys             []APIKey         `json:"keys"`
}
type History struct {
	Revision  int64     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	Actor     string    `json:"actor"`
	Changes   []string  `json:"changes"`
}
type APIKey struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"created_at"`
}
type NodeStatus struct {
	// Derived by the controller from authenticated transport, never from the wire.
	ViaWSS     bool         `json:"-"`
	Update     *UpdateState `json:"update,omitempty"`
	Exits      []ExitStatus `json:"exits,omitempty"`
	Resources  *Resources   `json:"resources,omitempty"`
	Limits     *LimitReport `json:"limits,omitempty"`
	Diverged   bool         `json:"diverged,omitempty"`
	MeterError string       `json:"meter_error,omitempty"`
	ID         string       `json:"id"`
	Enrolled   bool         `json:"enrolled"`
	Online     bool         `json:"online"`
	LastSeen   *time.Time   `json:"last_seen"`
	Version    string       `json:"version"`
	Drivers    []string     `json:"drivers"`
	Revision   int64        `json:"revision"`
	Error      string       `json:"error"`
	Interfaces []string     `json:"interfaces"`
	RXRate     uint64       `json:"rx_rate"`
	TXRate     uint64       `json:"tx_rate"`

	// Controller-only evidence for opting into GOST on a specific WG edge.
	GOSTWGGrants map[string]string `json:"gost_wg_grants,omitempty"`
}
type Job struct {
	ID        string    `json:"id"`
	Revision  int64     `json:"revision"`
	Status    string    `json:"status"` // pending, rolling_back, failed, succeeded
	Nodes     []string  `json:"nodes"`
	Completed int       `json:"completed"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Actor     string    `json:"actor"`
	Changes   []string  `json:"changes"`
}
type Usage struct {
	Day        string `json:"day"`
	NodeID     string `json:"node_id"`
	Role       string `json:"role"` // host, entry, transit
	ServiceID  string `json:"service_id"`
	ListenerID string `json:"listener_id"`
	RX         uint64 `json:"rx"`
	TX         uint64 `json:"tx"`
	Incomplete bool   `json:"incomplete"`
}
type Preview struct {
	ID   string `json:"id"`
	Plan Plan   `json:"plan"`
}
