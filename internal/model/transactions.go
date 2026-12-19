package model

// RuleReceipt is stored atomically with the target configuration. Never include
// the ledger in a portable backup, operator status or configuration validator.
type RuleReceipt struct {
	ID          string   `json:"id"`
	Controller  string   `json:"controller"`
	RequestHash string   `json:"request_hash"`
	Expires     int64    `json:"expires"`
	Revision    string   `json:"revision"`
	Rules       []string `json:"rules"`
	Status      string   `json:"status"`
	Count       int      `json:"changed"`
}
