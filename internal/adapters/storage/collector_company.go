package storage

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"
)

// OpenCollectionCompany gives a worker a store pinned to a single registered
// company. The root store retains ownership of the database and its lifetime.
func (s *Store) OpenCollectionCompany(ctx context.Context, company string) (*Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.openCollectionCompanyLocked(ctx, company)
}

func (s *Store) openCollectionCompanyLocked(ctx context.Context, company string) (*Store, error) {
	if !s.collector || s.closed || s.db == nil {
		return nil, errors.New("collection company requires collector mode")
	}
	unit, err := s.collectorCompanyLocked(ctx, company)
	if err != nil {
		return nil, err
	}
	// Lifecycle fields cannot be changed while the root lock is held.
	return unit, unit.checkActive()
}

// Only cold collector lookups need the catalog. A catalog transition may hold
// its mutex while opening another company, so honor the caller's deadline.
func (s *Store) openCollectionCompanyForIO(ctx context.Context, company string) *Store {
	if !s.waitForCatalog(ctx) {
		return nil
	}
	ready := make(chan *Store, 1)
	go func() {
		defer s.mu.Unlock()
		unit, err := s.openCollectionCompanyLocked(ctx, company)
		if err != nil {
			unit = nil
		}
		ready <- unit
	}()
	select {
	case <-ctx.Done():
		return nil
	case unit := <-ready:
		return unit
	}
}

func (s *Store) waitForCatalog(ctx context.Context) bool {
	if s.mu.TryLock() {
		return true
	}
	retry := time.NewTicker(time.Millisecond)
	defer retry.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-retry.C:
			if s.mu.TryLock() {
				return true
			}
		}
	}
}

// Local mode keeps the active-unit lock. The collector only needs that lock
// to resolve a company handle and never holds it while waiting for that company.
func (s *Store) lockCompany(ctx context.Context, company string) (*Store, func()) {
	return s.lockCompanyWriter(ctx, company)
}

func (s *Store) lockCompanyWriter(ctx context.Context, company string) (*Store, func()) {
	// ignored: most company operations need only the unit database.
	unit, _, unlock := s.lockCompanyWithCatalog(ctx, company)
	return unit, unlock
}

func (s *Store) lockCompanyWithCatalog(ctx context.Context, company string) (*Store, *sql.DB, func()) {
	s.mu.Lock()
	catalog := s.db
	if !s.collector || s.closed || catalog == nil {
		if s.collector {
			return s, catalog, observedCompanyUnlock(s.mu)
		}
		return s, catalog, s.mu.Unlock
	}
	unit, err := s.collectorCompanyLocked(ctx, company)
	s.mu.Unlock()
	if err != nil {
		return &Store{}, nil, func() {}
	}
	unit.mu.Lock()
	return unit, catalog, observedCompanyUnlock(unit.mu)
}

func (s *Store) collectorCompanyLocked(ctx context.Context, company string) (*Store, error) {
	if unit := s.companyUnits[company]; unit != nil {
		return unit, nil
	}
	var registered string
	if err := s.db.QueryRowContext(ctx, "SELECT id FROM companies WHERE id=?", company).Scan(&registered); err != nil {
		return nil, err
	}
	db, info, err := s.openVerifiedUnit(registered)
	if err != nil {
		return nil, err
	}
	unit := &Store{mu: new(sync.Mutex), collector: true, pinnedCompany: true, dir: s.dir, installation: s.installation,
		atlasWake: make(chan struct{}, 1),
		unit:      db, unitID: company, unitInfo: info, now: s.now,
		equipSeq: nextEquipModSeq(), pppoeSeq: nextEquipModSeq()}
	state, err := unit.prepareCompanyIO(company, info)
	if err != nil {
		db.Close()
		return nil, err
	}
	unit.activeIO.Store(state)
	if s.companyUnits == nil {
		s.companyUnits = make(map[string]*Store)
	}
	s.companyUnits[company] = unit
	s.collectorIO.Store(company, state)
	return unit, nil
}

// The root lock keeps resolution and teardown ordered, even for a staged promotion.
func (s *Store) closeCompanyUnits() error {
	var err error
	for company, unit := range s.companyUnits {
		s.collectorIO.Delete(company)
		unit.mu.Lock()
		err = errors.Join(err, unit.closeCompanyIO(), unit.unit.Close())
		unit.unit = nil
		unit.mu.Unlock()
	}
	s.companyUnits = nil
	return err
}

// CollectorDeviceIDs scopes connection diagnostics to the selected company's inventory.
func (s *Store) CollectorDeviceIDs(ctx context.Context, company string) (map[string]bool, error) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unitID != company || unit.unit == nil {
		return nil, errors.New("collector company unavailable")
	}
	rows, err := unit.unit.QueryContext(ctx, "SELECT id FROM devices WHERE purged_at=''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make(map[string]bool)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids[id] = true
	}
	return ids, rows.Err()
}
