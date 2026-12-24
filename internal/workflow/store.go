package workflow

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"realmctl/internal/storage"
	"realmctl/internal/store"
)

var (
	ErrStore    = errors.New("workflow_store_unavailable")
	ErrDisk     = errors.New("insufficient_storage")
	ErrLoop     = errors.New("routing_loop")
	ErrConflict = errors.New("stale_revision")
	ErrCapacity = errors.New("catalog_limit")
)

type DB struct {
	size                int
	claims              growth
	running             map[string]Path
	limits              Limits
	jobs                map[string]jobIndex
	last                Cleanup
	duplicates, expired int64
	expirations         []Summary
	mu                  sync.RWMutex
	base                string
	catalog             Catalog
	err                 error
	free                func(string) (uint64, bool)
}

func Open(dir string) *DB {
	db := &DB{limits: DefaultLimits(), jobs: map[string]jobIndex{}, base: filepath.Join(dir, "workflows"), catalog: NewCatalog(), free: storage.Free}
	if dir == "" {
		db.err = ErrStore
		return db
	}
	info, err := os.Lstat(db.base)
	if errors.Is(err, os.ErrNotExist) {
		return db
	}
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		db.err = ErrStore
		return db
	}
	db.catalog = Catalog{}
	err = readJSON(db.base, "catalog.json", MaxCatalog, &db.catalog)
	if os.IsNotExist(err) {
		db.catalog = NewCatalog()
	} else if err != nil || db.catalog.Version != 1 || db.catalog.Profiles == nil || db.catalog.Owners == nil || db.catalog.Paths == nil || db.catalog.Points == nil || db.catalog.Applied == nil {
		db.err = ErrStore
	}
	if db.err == nil && err == nil {
		value := db.catalog.Integrity
		db.catalog.Integrity = ""
		if value == "" || value != Hash(db.catalog) {
			db.err = ErrStore
		}
		db.catalog.Integrity = value
	}
	if db.err == nil {
		if b, e := json.Marshal(db.catalog); e == nil {
			db.size = len(b)
		}
		db.catalog.indexReferences()
		db.err = db.loadJobs()
	}
	return db
}

func readJSON(dir, name string, limit int64, dst any) error {
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() < 1 || info.Size() > limit {
		return ErrStore
	}
	f, err := os.Open(path)
	if err != nil {
		return ErrStore
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) != info.Size() || json.Unmarshal(raw, dst) != nil {
		return ErrStore
	}
	return nil
}
func (db *DB) ensure(size int) error {
	if db.err != nil {
		return db.err
	}
	if free, ok := db.free(filepath.Dir(db.base)); !ok || free < storage.ReserveBytes+uint64(size) {
		return ErrDisk
	}
	if err := os.MkdirAll(db.base, 0700); err != nil {
		return ErrStore
	}
	if fi, err := os.Lstat(db.base); err != nil || !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return ErrStore
	}
	return nil
}
func (db *DB) Ready() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.ensure(1 << 20)
}
func (db *DB) Err() error { db.mu.RLock(); defer db.mu.RUnlock(); return db.err }

// Read snapshots, including all nested collections, are immutable.
func (db *DB) Read() Catalog { db.mu.RLock(); defer db.mu.RUnlock(); return db.catalog }
func (db *DB) Update(fn func(*Catalog) error) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.updateLocked(fn)
}
func (db *DB) updateLocked(fn func(*Catalog) error) error {
	if db.err != nil {
		return db.err
	}
	raw, err := json.Marshal(db.catalog)
	var next Catalog
	if err != nil || json.Unmarshal(raw, &next) != nil {
		return ErrStore
	}
	if err = fn(&next); err != nil {
		return err
	}
	if len(next.PanelChecks) > MaxProfiles || len(next.Profiles) > MaxProfiles || len(next.Owners)+db.claims.owners > MaxBindings || len(next.Paths)+db.claims.paths > MaxPaths || len(next.Points) > 2048 {
		return ErrCapacity
	}
	for id := range next.Applied {
		entry, ok := db.jobs[id]
		if !ok || !active(entry.Status) && !protected(entry.Status) {
			delete(next.Applied, id)
		}
	}
	next.Epoch++
	next.Integrity = ""
	next.Integrity = Hash(next)
	raw, err = json.Marshal(next)
	if err != nil {
		return ErrStore
	}
	if len(raw)+db.claims.bytes > MaxCatalog {
		return ErrCapacity
	}
	if err = db.ensure(len(raw)); err != nil {
		return err
	}
	if store.WritePrivate(filepath.Join(db.base, "catalog.json"), raw) != nil {
		return ErrStore
	}
	next.indexReferences()
	db.size = len(raw)
	db.catalog = next
	return nil
}

// DetachRevoked removes only local metadata. Never infer that a device rule
// may be deleted because its issuing application no longer exists.
func (db *DB) DetachRevoked(id, app, revision string) error {
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, j := range db.jobs {
		if (active(j.Status) || protected(j.Status)) && slices.Contains(j.Paths, id) {
			return ErrInFlight
		}
	}
	return db.updateLocked(func(c *Catalog) error {
		path, ok := c.Paths[id]
		if !ok {
			return ErrMissing
		}
		if app == "" || path.App != app || path.Revision != revision || revision == "" {
			return ErrConflict
		}
		delete(c.Paths, id)
		for key, p := range c.Points {
			if p.Path == id {
				delete(c.Points, key)
			}
		}
		for _, h := range path.Hops {
			key := Key(h.Server, h.Rule)
			owner, ok := c.Owners[key]
			if ok && owner.App == app && len(c.References(h.Server, h.Rule)) == 0 {
				owner.PathManaged = false
				c.Owners[key] = owner
			}
		}
		return nil
	})
}
