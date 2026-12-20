package workflow

import (
	"encoding/json"
	"slices"
	"sync"
)

// Reserve enough space for per-device after-images, strong receipts, rollback
// slots and canonical path IDs before the first device change. The serialized
// limit is checked again on every actual write.
func projectedSize(j Job, initial int) int {
	room := 2048 + len(j.Plan.Bindings)*512 + len(j.Plan.Steps)*640 + maxKeysPerJob*256
	for _, step := range j.Plan.Steps {
		before, _ := json.Marshal(step.Before)
		batch, _ := json.Marshal(step.Batch)
		room += len(before) + len(batch) + len(step.Batch.Changes)*384
	}
	return initial + room
}

type growth struct{ bytes, owners, paths int }

// CatalogReservation is an in-memory claim only, never a client-supplied
// lock. Recovery rechecks capacity. Other writes must leave this room free.
type CatalogReservation struct {
	db    *DB
	room  growth
	paths []string
	once  sync.Once
}

func (db *DB) Reserve(plan Plan) (*CatalogReservation, error) {
	g := growth{bytes: 1024}
	for _, s := range plan.Steps {
		for _, e := range s.Batch.Changes {
			switch e.Action {
			case "create":
				g.owners++
				g.bytes += 512
			case "delete":
				if _, ok := db.Read().Owners[Key(s.Server, e.ID)]; ok {
					g.owners--
				}
			}
		}
	}
	for _, b := range plan.Bindings {
		if b.After == nil {
			g.paths--
			continue
		}
		raw, _ := json.Marshal(b.After)
		size := len(raw) + 512
		if b.Before == nil {
			g.paths++
		} else {
			prior, _ := json.Marshal(b.Before)
			size -= len(prior)
		}
		g.bytes += max(0, size)
	}
	g.paths = max(0, g.paths)
	g.owners = max(0, g.owners)
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.err != nil {
		return nil, db.err
	}
	if db.size+db.claims.bytes+g.bytes > MaxCatalog || len(db.catalog.Owners)+db.claims.owners+g.owners > MaxBindings || len(db.catalog.Paths)+db.claims.paths+g.paths > MaxPaths {
		return nil, ErrCapacity
	}
	// Jobs on different servers can still use the same external path ID
	// or create reciprocal routes. Claim their projected bindings under
	// the same short mutex as capacity, before any device write.
	for _, b := range plan.Bindings {
		if b.Before != nil && db.catalog.Paths[b.Before.ID].Revision != b.Before.Revision {
			return nil, ErrConflict
		}
		if b.After != nil {
			id := b.After.ID
			if _, busy := db.running[id]; busy || b.Before == nil && db.catalog.Paths[id].ID != "" {
				return nil, ErrConflict
			}
		}
	}
	if err := db.catalog.CheckRouting(plan.Bindings, db.running); err != nil {
		return nil, err
	}
	if err := db.ensure(db.size + db.claims.bytes + g.bytes + maxJobBytes); err != nil {
		return nil, err
	}
	db.claims.bytes += g.bytes
	db.claims.owners += g.owners
	db.claims.paths += g.paths
	r := &CatalogReservation{db: db, room: g}
	for _, b := range plan.Bindings {
		if b.After == nil {
			continue
		}
		if db.running == nil {
			db.running = make(map[string]Path)
		}
		p := *b.After
		p.Hops = slices.Clone(p.Hops)
		db.running[p.ID] = p
		r.paths = append(r.paths, p.ID)
	}
	return r, nil
}
func (r *CatalogReservation) releaseLocked() {
	for _, id := range r.paths {
		delete(r.db.running, id)
	}
	r.db.claims.bytes -= r.room.bytes
	r.db.claims.owners -= r.room.owners
	r.db.claims.paths -= r.room.paths
}
func (r *CatalogReservation) Release() {
	r.db.mu.Lock()
	defer r.db.mu.Unlock()
	r.once.Do(r.releaseLocked)
}
func (r *CatalogReservation) Publish(fn func(*Catalog) error) error {
	r.db.mu.Lock()
	defer r.db.mu.Unlock()
	err := ErrConflict
	r.once.Do(func() { r.releaseLocked(); err = r.db.updateLocked(fn) })
	return err
}
