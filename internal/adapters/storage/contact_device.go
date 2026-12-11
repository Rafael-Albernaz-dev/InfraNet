package storage

import (
	"context"
	"database/sql"
	"errors"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) ReadContactDevice(ctx context.Context, company, id string) (equipment.State, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.State{}, equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.State{}, equipment.Unavailable
	}
	return unit.loadContactDevice(ctx, unit.unit, company, id)
}

func (s *Store) loadContactDevice(ctx context.Context, q queryer, company, id string) (equipment.State, equipment.Code) {
	state := equipment.State{Installation: s.installation, Company: company}
	d, err := scanEquipmentDevice(q.QueryRowContext(ctx, equipmentDeviceSelect+" AND d.id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return state, equipment.Changed
	}
	if err != nil {
		return state, equipment.Unavailable
	}
	login := &equipment.CPELogin{}
	err = q.QueryRowContext(ctx, "SELECT login,origin,created_at FROM cpe_logins WHERE device_id=?", d.ID).
		Scan(&login.Login, &login.Origin, &login.CreatedAt)
	if err == nil {
		d.CPELogin = login
	} else if !errors.Is(err, sql.ErrNoRows) {
		return state, equipment.Unavailable
	}
	state.Devices = []equipment.Device{d}
	return loadContactCredential(ctx, q, state, d.CredentialID)
}

func (s *Store) ReadContactCredential(ctx context.Context, company, id string) (equipment.State, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return equipment.State{}, equipment.Changed
	}
	if unit.checkActive() != nil {
		return equipment.State{}, equipment.Unavailable
	}
	state := equipment.State{Installation: unit.installation, Company: company}
	return loadContactCredential(ctx, unit.unit, state, id)
}

func loadContactCredential(ctx context.Context, q queryer, state equipment.State, id string) (equipment.State, equipment.Code) {
	var credential equipment.SealedCredential
	err := q.QueryRowContext(ctx, "SELECT id,revision,username,alias,envelope FROM credentials WHERE id=?", id).
		Scan(&credential.Metadata.ID, &credential.Metadata.Revision, &credential.Metadata.User, &credential.Metadata.Alias, &credential.Envelope)
	if errors.Is(err, sql.ErrNoRows) {
		return state, equipment.OK
	}
	if err != nil {
		return state, equipment.Unavailable
	}
	state.Credentials = []equipment.SealedCredential{credential}
	err = q.QueryRowContext(ctx, "SELECT envelope FROM vault_key WHERE singleton=1").Scan(&state.WrappedKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return state, equipment.Unavailable
	}
	return state, equipment.OK
}

func (s *Store) UpdateContactDevice(ctx context.Context, company, id string, update func(*equipment.State) equipment.Code) equipment.Code {
	return s.ppWriteEquipment(ctx, company, func(tx *sql.Tx) equipment.Code {
		state, code := s.loadContactDevice(ctx, tx, company, id)
		if code != equipment.OK {
			return code
		}
		if code = update(&state); code != equipment.OK {
			return code
		}
		d := state.Devices[0]
		if code = persistEquipmentDevice(ctx, tx, d); code != equipment.OK {
			return code
		}
		if err := recordCPEAuthRefusal(ctx, tx, d); err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}
