// Package integration keeps third-party identities and operational metadata
// separate from the exported forwarding configuration and panel credentials.
package integration

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"realmctl/internal/ops"
	"realmctl/internal/storage"
	"realmctl/internal/store"
)

const (
	Retention        = 24 * time.Hour
	MaxOperations    = 2048
	MaxRegistryBytes = 32 << 20
	MaxDeliveries    = 1024
)

var ErrUnavailable = errors.New("应用数据不可用，请核对数据目录、权限和 integrations.json")
var ErrLimit = errors.New("已达到容量上限，请稍后再试")
var ErrGrant = errors.New("应用授权无效或已失效")
var ErrSkip = errors.New("no changes")

func Random(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic("secure randomness unavailable")
	}
	return hex.EncodeToString(buf)
}
func Secret(prefix string) string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		panic("secure randomness unavailable")
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf)
}
func Digest(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}
func Equal(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

type Receipt struct {
	ID       string    `json:"operation_id"`
	Server   string    `json:"server_id"`
	Action   string    `json:"action"`
	RuleID   string    `json:"rule_id,omitempty"`
	RuleIDs  []string  `json:"rule_ids,omitempty"`
	Enabled  *bool     `json:"enabled,omitempty"`
	Status   string    `json:"status"`
	Revision string    `json:"revision,omitempty"`
	Changed  int       `json:"changed"`
	Created  time.Time `json:"created_at"`
}
type Operation struct {
	Tenant      string         `json:",omitempty"`
	RequestHash string         `json:",omitempty"`
	ArchiveNote string         `json:",omitempty"`
	Authority   string         `json:",omitempty"`
	Edits       []ops.RuleEdit `json:",omitempty"`
	Receipt
	AppID     string
	Principal string
	KeyHash   string
	Signature string
	Scope     string
	Response  int
	Problem   string
}
type Authorization struct {
	UserHint, UserVersion                               string
	AppID, KeyID, Subject, Audience, State, Challenge   string
	BrowserHash, CodeHash, DeviceHash, UserCode, Status string
	Scopes                                              []string
	Expires, NextPoll                                   time.Time
	Interval                                            int
}
type Token struct {
	CodeHash, UserVersion                                            string
	AppID, KeyID, Subject, Audience, AccessHash, RefreshHash, Family string
	Scopes                                                           []string
	Expires, RefreshExpires                                          time.Time
	Used                                                             []string
}
type Event struct {
	Tenant   string    `json:"tenant,omitempty"`
	Resource string    `json:"resource_id,omitempty"`
	Status   string    `json:"status,omitempty"`
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Time     time.Time `json:"at"`
	AppID    string    `json:"app_id"`
	Server   string    `json:"server_id"`
	Online   *bool     `json:"online,omitempty"`
	Running  *bool     `json:"realm_running,omitempty"`
	Alert    string    `json:"alert,omitempty"`
	Revision string    `json:"revision,omitempty"`
}
type Delivery struct {
	Boundary   string   `json:",omitempty"`
	Authority  string   `json:",omitempty"`
	Servers    []string `json:",omitempty"`
	Proposal   bool     `json:",omitempty"`
	Path       bool     `json:",omitempty"`
	Event      Event
	Attempt    int
	Next       time.Time
	Generation string
	Failed     bool
}
type RelayReply struct {
	ID        string          `json:"id"`
	Status    int             `json:"status"`
	ETag      string          `json:"etag,omitempty"`
	Body      json.RawMessage `json:"body"`
	RequestID string          `json:"request_id"`
}
type State struct {
	Version        int
	Apps           map[string]Entry
	Operations     map[string]Operation
	Authorizations map[string]Authorization
	Tokens         map[string]Token
	Deliveries     []Delivery
	Observed       map[string]Observation
}
type Observation struct {
	Online, Running        bool
	Alert, Revision, Quota string
}
type DB struct {
	mu      sync.RWMutex
	dir     string
	current State
	err     error
	auditMu sync.Mutex
}

// Snapshots are immutable. Update clones before invoking its callback, then
// publishes the new contents only after writing an atomic, private file.
func Open(dir string) *DB {
	db := &DB{dir: dir}
	filename := filepath.Join(dir, "integrations.json")
	info, err := os.Lstat(filename)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > MaxRegistryBytes*2) {
		db.err = ErrUnavailable
		return db
	}
	var raw []byte
	if err == nil {
		raw, err = os.ReadFile(filename)
	}
	if errors.Is(err, os.ErrNotExist) {
		db.current = State{Version: 1}
	} else if err != nil || json.Unmarshal(raw, &db.current) != nil || db.current.Version != 1 {
		db.err = ErrUnavailable
		return db
	}
	db.current.init()
	// Do not automatically repeat a write after a restart. A caller can query
	// the target journal to reconcile this intent.
	for id, op := range db.current.Operations {
		if op.Status == "pending" {
			op.Status, op.Response, op.Problem = "outcome_unknown", 502, "outcome_unknown"
			db.current.Operations[id] = op
		}
	}
	return db
}
func (s *State) init() {
	if s.Apps == nil {
		s.Apps = map[string]Entry{}
	}
	if s.Operations == nil {
		s.Operations = map[string]Operation{}
	}
	if s.Authorizations == nil {
		s.Authorizations = map[string]Authorization{}
	}
	if s.Tokens == nil {
		s.Tokens = map[string]Token{}
	}
	if s.Observed == nil {
		s.Observed = map[string]Observation{}
	}
}
func (s *State) Prune(now time.Time) {
	for k, v := range s.Operations {
		if v.Status != "outcome_unknown" && v.Status != "pending" && !v.Created.Add(Retention).After(now) {
			delete(s.Operations, k)
		}
	}
	for k, v := range s.Authorizations {
		if !v.Expires.After(now) {
			delete(s.Authorizations, k)
		}
	}
	for k, v := range s.Tokens {
		if !v.RefreshExpires.After(now) {
			delete(s.Tokens, k)
		}
	}
	keep := s.Deliveries[:0]
	for _, d := range s.Deliveries {
		a, ok := s.Apps[d.Event.AppID]
		if ok && a.Expires.After(now) && a.HookKeyID == d.Generation && d.Event.Time.Add(Retention).After(now) {
			keep = append(keep, d)
		}
	}
	s.Deliveries = keep
}
func (db *DB) Read() State { db.mu.RLock(); defer db.mu.RUnlock(); return db.current }
func (db *DB) Err() error  { return db.err }
func (db *DB) Update(fn func(*State) error) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.err != nil {
		return db.err
	}
	raw, err := json.Marshal(db.current)
	var next State
	if err != nil || json.Unmarshal(raw, &next) != nil {
		return ErrUnavailable
	}
	next.init()
	next.Prune(time.Now())
	if err = fn(&next); err != nil {
		return err
	}
	priorSize := len(raw)
	raw, err = json.Marshal(next)
	if len(raw) > MaxRegistryBytes && len(raw) > priorSize {
		return ErrLimit
	}
	if free, ok := storage.Free(db.dir); ok && free < uint64(len(raw))+(1<<20) {
		return ErrUnavailable
	}
	if err != nil {
		return ErrUnavailable
	}
	if store.WritePrivate(filepath.Join(db.dir, "integrations.json"), raw) != nil {
		return ErrUnavailable
	}
	db.current = next
	return nil
}

type Audit struct {
	At        time.Time `json:"at"`
	Request   string    `json:"request_id,omitempty"`
	App       string    `json:"app_id"`
	Key       string    `json:"key_id,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	Server    string    `json:"server_id,omitempty"`
	Action    string    `json:"action"`
	Code      int       `json:"status"`
	Result    string    `json:"result,omitempty"`
	Operation string    `json:"operation_id,omitempty"`
	Duration  int64     `json:"duration_ms,omitempty"`
}

// Record only server-selected identifiers. Never include URLs, submitted
// values, credentials, or raw upstream errors in this log.
func (db *DB) Record(row Audit) error {
	db.auditMu.Lock()
	defer db.auditMu.Unlock()
	row.At = time.Now().UTC()
	name := filepath.Join(db.dir, "app-audit.jsonl")
	info, e := os.Lstat(name)
	if e == nil && !info.Mode().IsRegular() {
		return ErrUnavailable
	}
	if e == nil && info.Size() >= storage.AuditRotation {
		if err := os.Rename(name, name+".1"); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return ErrUnavailable
	}
	err = json.NewEncoder(f).Encode(row)
	if e := f.Close(); err == nil {
		err = e
	}
	return err
}
func (db *DB) Audit(app string, limit int) ([]Audit, error) {
	db.auditMu.Lock()
	defer db.auditMu.Unlock()
	if limit < 1 || limit > 500 {
		limit = 100
	}
	out := []Audit{}
	for _, suffix := range []string{".1", ""} {
		path := filepath.Join(db.dir, "app-audit.jsonl"+suffix)
		if fi, e := os.Lstat(path); e == nil && !fi.Mode().IsRegular() {
			return nil, ErrUnavailable
		}
		f, err := os.Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, ErrUnavailable
		}
		dec := json.NewDecoder(io.LimitReader(f, 3<<20))
		for {
			var row Audit
			err = dec.Decode(&row)
			if err != nil {
				break
			}
			if app == "" || app == row.App {
				out = append(out, row)
			}
		}
		f.Close()
		if err != io.EOF {
			return nil, fmt.Errorf("读取应用审计日志失败")
		}
	}
	if len(out) > limit {
		out = out[len(out)-limit:]
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// Expired callbacks and legacy receipts must disappear even if the
// application stops making writes. A quiet cycle performs no disk write.
func (db *DB) Collect(now time.Time) error {
	if db.err != nil {
		return db.err
	}
	st := db.Read()
	needed := false
	for _, d := range st.Deliveries {
		a, ok := st.Apps[d.Event.AppID]
		if !ok || !a.Expires.After(now) || a.HookKeyID != d.Generation || !d.Event.Time.Add(Retention).After(now) {
			needed = true
			break
		}
	}
	for _, v := range st.Operations {
		if v.Status != "outcome_unknown" && v.Status != "pending" && !v.Created.Add(Retention).After(now) {
			needed = true
			break
		}
	}
	for _, v := range st.Authorizations {
		if !v.Expires.After(now) {
			needed = true
			break
		}
	}
	for _, v := range st.Tokens {
		if !v.RefreshExpires.After(now) {
			needed = true
			break
		}
	}
	if !needed {
		return nil
	}
	return db.Update(func(next *State) error { next.Prune(now); return nil })
}
