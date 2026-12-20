package workflow

import (
	"realmctl/internal/model"
	"realmctl/internal/ops"
	"time"
)

// Intent is the only user-supplied change document. An app cannot set IDs on
// new rules, supply an owner, a pre-change image, a status or a receipt.
type Intent struct {
	Rules []RuleGroup `json:"rules,omitempty"`
	Paths []PathEdit  `json:"paths,omitempty"`
}
type RuleGroup struct {
	Server  string         `json:"server_id"`
	Changes []ops.RuleEdit `json:"changes"`
}
type PathEdit struct {
	Action string `json:"action"`
	ID     string `json:"id,omitempty"`
	Spec   *Spec  `json:"path,omitempty"`
}
type Spec struct {
	Name     string `json:"name"`
	Group    string `json:"group,omitempty"`
	Priority int    `json:"priority,omitempty"`
	External string `json:"external_id,omitempty"`
	Client   string `json:"client_address_id,omitempty"`
	TCP      bool   `json:"tcp"`
	UDP      bool   `json:"udp"`
	Enabled  *bool  `json:"enabled"`
	Hops     []Link `json:"hops"`
	Host     string `json:"target_host"`
	Port     int    `json:"target_port"`
}
type Link struct {
	Server  string `json:"server_id"`
	Rule    string `json:"rule_id,omitempty"`
	Listen  string `json:"listen_addr"`
	Port    int    `json:"listen_port"`
	Address string `json:"address_id,omitempty"`
	Start   int    `json:"start,omitempty"`
	Step    int    `json:"step,omitempty"`
}
type Step struct {
	Server       string        `json:"server_id"`
	Revision     string        `json:"before_revision"`
	Batch        ops.RuleEdits `json:"batch"`
	Before       []model.Rule  `json:"before"`
	Transaction  string        `json:"transaction,omitempty"`
	State        string        `json:"status,omitempty"`
	Result       string        `json:"after_revision,omitempty"`
	RuleIDs      []string      `json:"rule_ids,omitempty"`
	Actual       []model.Rule  `json:"actual,omitempty"`
	UndoID       string        `json:"undo_id,omitempty"`
	UndoRevision string        `json:"undo_revision,omitempty"`
	Reason       string        `json:"reason,omitempty"`
}
type BindingChange struct {
	Action string `json:"action"`
	Before *Path  `json:"before,omitempty"`
	After  *Path  `json:"after,omitempty"`
}
type Pin struct {
	Server   string `json:"server_id"`
	Revision string `json:"revision"`
	Profile  string `json:"profile"`
}
type Plan struct {
	Decision Decision        `json:"decision"`
	Pins     []Pin           `json:"pins"`
	Steps    []Step          `json:"steps"`
	Bindings []BindingChange `json:"bindings,omitempty"`
	Claims   []Claim         `json:"claims,omitempty"`
	Reused   int             `json:"reused"`
	Actions  int             `json:"actions"`
	Impact   []string        `json:"affected_paths,omitempty"`
}
type Claim struct {
	Server string `json:"server_id"`
	Port   int    `json:"port"`
}
type Replay struct {
	Hash      string    `json:"key_hash"`
	Signature string    `json:"signature"`
	Until     time.Time `json:"until"`
}
type Identity struct {
	App         string   `json:"app_id"`
	Tenant      string   `json:"tenant"`
	Subject     string   `json:"subject"`
	Generation  string   `json:"generation"`
	Source      string   `json:"source"`
	Scopes      []string `json:"scopes"`
	Family      string   `json:"family,omitempty"`
	UserVersion string   `json:"user_version,omitempty"`
}
type Summary struct {
	ID            string     `json:"id"`
	App           string     `json:"app_id"`
	Tenant        string     `json:"tenant"`
	Subject       string     `json:"subject"`
	Source        string     `json:"source"`
	Status        string     `json:"status"`
	Reason        string     `json:"code,omitempty"`
	Approval      bool       `json:"requires_approval"`
	Actor         string     `json:"reviewer,omitempty"`
	Note          string     `json:"review_note,omitempty"`
	Servers       []string   `json:"servers"`
	Actions       int        `json:"actions"`
	PathCount     int        `json:"path_count"`
	Paths         []string   `json:"path_ids,omitempty"`
	Created       time.Time  `json:"created_at"`
	Expires       time.Time  `json:"expires_at"`
	Updated       time.Time  `json:"updated_at"`
	Decided       *time.Time `json:"decided_at,omitempty"`
	ReservedUntil *time.Time `json:"reserved_until,omitempty"`
	Revision      string     `json:"revision"`
}
type Job struct {
	Projected int    `json:"projected_bytes,omitempty"`
	Command   string `json:"command,omitempty"`
	Summary
	Identity        Identity `json:"identity"`
	ReviewerVersion string   `json:"reviewer_version,omitempty"`
	Intent          Intent   `json:"intent"`
	Plan            Plan     `json:"plan"`
	Baseline        string   `json:"baseline"`
	IntentHash      string   `json:"intent_hash"`
	Keys            []Replay `json:"keys"`
	Compact         bool     `json:"compact,omitempty"`
}

func (j Job) Active() bool { return active(j.Status) }
func active(s string) bool {
	return s == "pending" || s == "approved" || running(s)
}
func running(s string) bool {
	return s == "executing" || s == "rolling_back"
}
func protected(s string) bool {
	return s == "partial" || s == "outcome_unknown" || s == "rollback_failed"
}
func (j Job) Recoverable() bool { return protected(j.Status) }
func (j Job) Boundary() string  { return Hash(j.Identity) }
