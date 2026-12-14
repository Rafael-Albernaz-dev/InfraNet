package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/equipment"
	"sync/atomic"
)

var processEquipModSeq atomic.Uint64

func nextEquipModSeq() *atomic.Uint64 {
	seq := new(atomic.Uint64)
	seq.Store(processEquipModSeq.Add(1))
	return seq
}

func (s *Store) CountTrashedEquipment(ctx context.Context, id string) (int, equipment.Code) {
	s, unlock := s.lockCompany(ctx, id)
	defer unlock()
	if s.unit == nil || s.unitID != id {
		return 0, equipment.Changed
	}
	if s.checkActive() != nil {
		return 0, equipment.Unavailable
	}
	var count int
	if err := s.unit.QueryRowContext(ctx, "SELECT count(*) FROM devices WHERE trashed_at<>''").Scan(&count); err != nil {
		return 0, equipment.Unavailable
	}
	return count, equipment.OK
}

// All callbacks are short and serialized with active-unit changes. Network IO is
// never performed inside this transaction or while retaining the active unit.
func (s *Store) ReadEquipment(ctx context.Context, id string) (equipment.State, equipment.Code) {
	s, unlock := s.lockCompany(ctx, id)
	defer unlock()
	if s.unit == nil || s.unitID != id {
		return equipment.State{}, equipment.Changed
	}
	if s.checkActive() != nil {
		return equipment.State{}, equipment.Unavailable
	}
	st, e := s.loadEquipment(ctx, s.unit, id)
	if e != nil {
		return equipment.State{}, equipment.Unavailable
	}
	return st, equipment.OK
}
func (s *Store) loadEquipment(ctx context.Context, q queryer, id string) (equipment.State, error) {
	st := equipment.State{Installation: s.installation,
		Company:     id,
		Credentials: []equipment.SealedCredential{},
		Devices:     []equipment.Device{},
		Operations:  []equipment.Operation{}}
	if err := loadEquipmentCredentials(ctx, q, &st); err != nil {
		return st, err
	}
	if err := loadEquipmentGroups(ctx, q, &st); err != nil {
		return st, err
	}
	if err := loadEquipmentDevices(ctx, q, &st); err != nil {
		return st, err
	}
	if err := loadCPELogins(ctx, q, &st); err != nil {
		return st, err
	}
	if err := loadConfigSummaries(ctx, q, &st); err != nil {
		return st, err
	}
	if err := loadPulsePolicies(ctx, q, &st); err != nil {
		return st, err
	}
	if err := loadEquipmentOperations(ctx, q, &st); err != nil {
		return st, err
	}
	return st, nil
}
func (s *Store) UpdateEquipment(ctx context.Context, id string, fn func(*equipment.State) equipment.Code) equipment.Code {
	s, unlock := s.lockCompany(ctx, id)
	defer unlock()
	if s.unit == nil || s.unitID != id {
		return equipment.Changed
	}
	if s.checkActive() != nil {
		return equipment.Unavailable
	}
	tx, err := s.unit.BeginTx(ctx, nil)
	if err != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	state, err := s.loadEquipment(ctx, tx, id)
	if err != nil {
		return equipment.Unavailable
	}
	old, err := cloneEquipmentState(state)
	if err != nil {
		return equipment.Unavailable
	}
	if code := fn(&state); code != equipment.OK {
		return code
	}
	if code := persistEquipmentChanges(ctx, tx, old, state); code != equipment.OK {
		return code
	}
	s.observe("before-equipment-commit")
	if tx.Commit() != nil {
		return equipment.Unavailable
	}
	s.bumpEquipSeq()
	return equipment.OK
}

// EquipmentModSeq returns a monotonic counter bumped whenever a company's
// equipment or credential rows commit, letting background schedulers skip
// full inventory reloads when nothing changed.
func (s *Store) EquipmentModSeq(company string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.collector && s.unitID != company {
		if unit := s.companyUnits[company]; unit != nil && unit.equipSeq != nil {
			return unit.equipSeq.Load()
		}
		return 0
	}
	if s.unitID != company || s.equipSeq == nil {
		return 0
	}
	return s.equipSeq.Load()
}

func (s *Store) bumpEquipSeq() {
	if s.equipSeq != nil {
		s.equipSeq.Store(processEquipModSeq.Add(1))
	}
}

func (s *Store) bumpPPPoESeq() {
	if s.pppoeSeq != nil {
		s.pppoeSeq.Store(processEquipModSeq.Add(1))
	}
}

// PPPoESessionsModSeq returns a monotonic counter bumped whenever a company's
// current PPPoE session snapshot commits.
func (s *Store) PPPoESessionsModSeq(company string) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.collector && s.unitID != company {
		if unit := s.companyUnits[company]; unit != nil && unit.pppoeSeq != nil {
			return unit.pppoeSeq.Load()
		}
		return 0
	}
	if s.unitID != company || s.pppoeSeq == nil {
		return 0
	}
	return s.pppoeSeq.Load()
}

func (s *Store) bumpCompanyPPPoESeq(company string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.collector && s.unitID != company {
		if unit := s.companyUnits[company]; unit != nil {
			unit.bumpPPPoESeq()
		}
		return
	}
	if s.unitID == company {
		s.bumpPPPoESeq()
	}
}

func (s *Store) bumpCompanyEquipSeq(company string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.collector && s.unitID != company {
		if unit := s.companyUnits[company]; unit != nil {
			unit.bumpEquipSeq()
		}
		return
	}
	if s.unitID == company {
		s.bumpEquipSeq()
	}
}

func (s *Store) ppWriteEquipment(ctx context.Context, company string, fn ppTx) equipment.Code {
	code := s.ppWrite(ctx, company, fn)
	if code == equipment.OK {
		s.bumpCompanyEquipSeq(company)
	}
	return code
}

func (s *Store) ppWritePPPoE(ctx context.Context, company string, bump bool, fn func(*Store, *sql.Tx) equipment.Code) equipment.Code {
	code := s.ppWriteUnit(ctx, company, fn)
	if code == equipment.OK && bump {
		s.bumpCompanyPPPoESeq(company)
	}
	return code
}
