package storage

import (
	"context"
	"errors"
	"os"
)

// OpenCollectionCompany gives a worker a store pinned to a single registered
// company. The root store retains ownership of the database and its lifetime.
func (s *Store) OpenCollectionCompany(ctx context.Context, company string) (*Store, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.collector || s.db == nil {
		return nil, errors.New("collection company requires collector mode")
	}
	return s.collectorCompanyLocked(ctx, company)
}

// companyLocked preserves the local selection boundary and resolves explicit
// company scopes only for the collector. Callers hold the shared store lock.
func (s *Store) companyLocked(ctx context.Context, company string) *Store {
	if !s.collector || s.db == nil || s.unitID == company {
		return s
	}
	if unit, err := s.collectorCompanyLocked(ctx, company); err == nil {
		return unit
	}
	return s
}

func (s *Store) collectorCompanyLocked(ctx context.Context, company string) (*Store, error) {
	if unit := s.companyUnits[company]; unit != nil {
		return unit, unit.checkActive()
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
	unit := &Store{mu: s.mu, collector: true, dir: s.dir, installation: s.installation,
		unit: db, unitID: company, unitInfo: info, now: s.now,
		equipSeq: nextEquipModSeq(), pppoeSeq: nextEquipModSeq()}
	if s.companyUnits == nil {
		s.companyUnits = make(map[string]*Store)
	}
	s.companyUnits[company] = unit
	return unit, nil
}

func (s *Store) closeCompanyUnits() {
	for _, unit := range s.companyUnits {
		unit.unit.Close()
	}
	s.companyUnits = nil
}
