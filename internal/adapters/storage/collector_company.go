package storage

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"sync"
)

// OpenCollectionCompany gives a worker a store pinned to a single registered
// company. The root store retains ownership of the database and its lifetime.
func (s *Store) OpenCollectionCompany(ctx context.Context, company string) (*Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.collector || s.db == nil {
		return nil, errors.New("collection company requires collector mode")
	}
	unit, err := s.collectorCompanyLocked(ctx, company)
	if err != nil {
		return nil, err
	}
	// Lifecycle fields cannot be changed while the root lock is held.
	return unit, unit.checkActive()
}

// Local mode keeps the active-unit lock. The collector only needs that lock
// to resolve a company handle and never holds it while waiting for that company.
func (s *Store) lockCompany(ctx context.Context, company string) (*Store, func()) {
	// ignored: most company operations need only the unit database.
	unit, _, unlock := s.lockCompanyWithCatalog(ctx, company)
	return unit, unlock
}

func (s *Store) lockCompanyWithCatalog(ctx context.Context, company string) (*Store, *sql.DB, func()) {
	s.mu.Lock()
	catalog := s.db
	if !s.collector || catalog == nil {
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
	path, err := s.unitPath(registered)
	if err != nil {
		return nil, err
	}
	db, err := s.openUnit(registered)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		db.Close()
		return nil, err
	}
	unit := &Store{mu: new(sync.Mutex), collector: true, dir: s.dir, installation: s.installation,
		atlasWake: make(chan struct{}, 1),
		unit:      db, unitID: company, unitInfo: info, now: s.now,
		equipSeq: nextEquipModSeq(), pppoeSeq: nextEquipModSeq()}
	if s.companyUnits == nil {
		s.companyUnits = make(map[string]*Store)
	}
	s.companyUnits[company] = unit
	return unit, nil
}

// The root lock keeps resolution and teardown ordered, even for a staged promotion.
func (s *Store) closeCompanyUnits() {
	for _, unit := range s.companyUnits {
		unit.mu.Lock()
		unit.unit.Close()
		unit.unit = nil
		unit.mu.Unlock()
	}
	s.companyUnits = nil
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
