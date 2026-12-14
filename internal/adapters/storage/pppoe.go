package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
)

type ppTx func(*sql.Tx) equipment.Code

func (s *Store) ppWrite(ctx context.Context, company string, fn ppTx) equipment.Code {
	return s.ppWriteUnit(ctx, company, func(_ *Store, tx *sql.Tx) equipment.Code { return fn(tx) })
}

// ppWriteUnit runs fn with the company unit already locked, so callers never
// resolve the unit again inside the transaction.
func (s *Store) ppWriteUnit(ctx context.Context, company string, fn func(*Store, *sql.Tx) equipment.Code) equipment.Code {
	s.observe("pp-phase-lock-start")
	s, unlock := s.lockCompanyWriter(ctx, company)
	defer unlock()
	s.observe("pp-phase-lock-end")
	if s.unit == nil || s.unitID != company {
		return equipment.Changed
	}
	if s.checkActive() != nil {
		return equipment.Unavailable
	}
	tx, e := s.unit.BeginTx(ctx, nil)
	if e != nil {
		return equipment.Unavailable
	}
	defer tx.Rollback()
	if c := fn(s, tx); c != equipment.OK {
		return c
	}
	s.observe("before-pppoe-commit")
	if ctx.Err() != nil || tx.Commit() != nil {
		return equipment.Unavailable
	}
	s.observe("pp-phase-commit-end")
	return equipment.OK
}
func ppTarget(ctx context.Context, q queryer, installation, company, id string, reveal bool) (equipment.PPTarget, equipment.Code) {
	t := equipment.PPTarget{Installation: installation, Company: company}
	d := &t.Device
	var observation, radioFamily sql.NullString
	e := q.QueryRowContext(ctx, `SELECT d.id,d.name,d.address,d.port,d.transport,COALESCE(d.credential_id,''),
		d.revision,d.active,d.fingerprint,COALESCE(extra.role,role.role,d.role),d.identity,d.observation,
		json_extract(r.body,'$.family'),d.trashed_at
		FROM devices d LEFT JOIN device_inventory_roles extra ON extra.device_id=d.id
		LEFT JOIN device_radio_roles role ON role.device_id=d.id
		LEFT JOIN radio_current r ON r.device_id=d.id WHERE d.id=?`, id).Scan(
		&d.ID, &d.Name, &d.Address, &d.Port, &d.Transport, &d.CredentialID, &d.Revision, &d.Active,
		&d.Fingerprint, &d.Role, &d.Identity, &observation, &radioFamily, &d.TrashedAt)
	if e == sql.ErrNoRows {
		return t, equipment.Invalid
	}
	if e != nil {
		return t, equipment.Unavailable
	}
	setPPReadTargetFamily(d, observation, radioFamily)
	c := &t.Credential
	if reveal {
		e = q.QueryRowContext(ctx, "SELECT id,revision,username,alias,envelope FROM credentials WHERE id=?", d.CredentialID).
			Scan(&c.Metadata.ID, &c.Metadata.Revision, &c.Metadata.User, &c.Metadata.Alias, &c.Envelope)
	} else {
		e = q.QueryRowContext(ctx, "SELECT id,revision FROM credentials WHERE id=?", d.CredentialID).Scan(&c.Metadata.ID, &c.Metadata.Revision)
	}
	if e == nil {
		e = q.QueryRowContext(ctx, "SELECT envelope FROM vault_key WHERE singleton=1").Scan(&t.Wrapped)
	}
	if e == sql.ErrNoRows {
		return t, equipment.MissingCredential
	}
	if e != nil {
		return t, equipment.Unavailable
	}
	return t, equipment.OK
}
func setPPReadTargetFamily(d *equipment.Device, observation, radioFamily sql.NullString) {
	if radioFamily.Valid {
		d.RadioSummary = &equipment.RadioSummary{Family: equipment.RadioFamily(radioFamily.String)}
	}
	if !observation.Valid {
		return
	}
	var version struct{ Family, Version string }
	if json.Unmarshal([]byte(observation.String), &version) == nil && version.Family != "" {
		d.Result = &equipment.Observation{Family: version.Family, Version: version.Version}
	}
}

func (s *Store) ReadPPTarget(ctx context.Context, company, id string, reveal bool) (equipment.PPTarget, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return equipment.PPTarget{}, equipment.Changed
	}
	if s.checkActive() != nil {
		return equipment.PPTarget{}, equipment.Unavailable
	}
	return ppTarget(ctx, s.unit, s.installation, company, id, reveal)
}

// ppReceipt returns known effects before checking the shared quota. It never prunes.
func ppReceipt(ctx context.Context, tx *sql.Tx, id, stamp string) (string, bool, equipment.Code) {
	var old, entity string
	e := tx.QueryRowContext(ctx, "SELECT stamp,entity FROM equipment_operations WHERE id=?", id).Scan(&old, &entity)
	if e == nil {
		if old != stamp {
			return "", true, equipment.Revision
		}
		return entity, true, equipment.OK
	}
	if e != sql.ErrNoRows {
		return "", false, equipment.Unavailable
	}
	var n int
	if tx.QueryRowContext(ctx, "SELECT count(*) FROM equipment_operations").Scan(&n) != nil {
		return "", false, equipment.Unavailable
	}
	if n >= equipment.MaxOperations {
		return "", false, equipment.Limit
	}
	return "", false, equipment.OK
}
func (s *Store) ReservePPCollection(ctx context.Context, company string, in equipment.PPInput, stamp, job string) (string, bool, equipment.Code) {
	entity, known := "", false
	c := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		if job == "" {
			return equipment.OK
		}
		t, c := ppTarget(ctx, tx, s.installation, company, in.DeviceID, false)
		if c != equipment.OK {
			return c
		}
		if t.Device.Revision != in.Revision {
			return equipment.Revision
		}
		if !t.Device.Active {
			return equipment.Inactive
		}

		a := equipment.PPAttempt{Epoch: in.WorkerEpoch, JobID: job, State: "RUNNING", Code: equipment.OK, At: in.SavedAt}
		b, _ := json.Marshal(a)
		_, e := tx.ExecContext(ctx, "INSERT INTO pppoe_attempts VALUES(?,?,?,?,?) ON CONFLICT(device_id,scope) DO UPDATE SET operation_id=excluded.operation_id,job_id=excluded.job_id,meta_json=excluded.meta_json", in.DeviceID, equipment.PPScope, in.Operation, job, string(b))
		if e != nil {
			return equipment.Unavailable
		}
		entity = job
		return equipment.OK
	})
	return entity, known, c
}
func ppGC(ctx context.Context, tx *sql.Tx) error {
	_, e := tx.ExecContext(ctx, "DELETE FROM pppoe_observations WHERE NOT EXISTS(SELECT 1 FROM pppoe_current WHERE observation_id=pppoe_observations.id) AND NOT EXISTS(SELECT 1 FROM pppoe_references WHERE observation_id=pppoe_observations.id)")
	return e
}
func nullablePP(s string) any {
	if s == "" {
		return nil
	}
	return s
}
func ppMeta(ctx context.Context, q queryer, device, id string) (*equipment.PPObservation, equipment.Code) {
	var b string
	e := q.QueryRowContext(ctx, "SELECT meta_json FROM pppoe_observations WHERE id=? AND device_id=? AND scope=?", id, device, equipment.PPScope).Scan(&b)
	if e == sql.ErrNoRows {
		return nil, equipment.ObservationMissing
	}
	if e != nil {
		return nil, equipment.Unavailable
	}
	var o equipment.PPObservation
	if json.Unmarshal([]byte(b), &o) != nil {
		return nil, equipment.Unavailable
	}
	return &o, equipment.OK
}
func (s *Store) PPObservation(ctx context.Context, company, device, id string) (*equipment.PPObservation, equipment.Code) {
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return nil, equipment.Changed
	}
	if s.checkActive() != nil {
		return nil, equipment.Unavailable
	}
	return ppMeta(ctx, s.unit, device, id)
}
func (s *Store) PPCurrent(ctx context.Context, company, device string) (equipment.PPView, equipment.Code) {
	v := equipment.PPView{}
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return v, equipment.Changed
	}
	if s.checkActive() != nil {
		return v, equipment.Unavailable
	}
	var id string
	e := s.unit.QueryRowContext(ctx, "SELECT observation_id FROM pppoe_current WHERE device_id=? AND scope=?", device, equipment.PPScope).Scan(&id)
	if e == nil {
		var c equipment.Code
		v.Current, c = ppMeta(ctx, s.unit, device, id)
		if c != equipment.OK {
			return v, c
		}
	} else if e != sql.ErrNoRows {
		return v, equipment.Unavailable
	}
	var b string
	e = s.unit.QueryRowContext(ctx, "SELECT meta_json FROM pppoe_attempts WHERE device_id=? AND scope=?", device, equipment.PPScope).Scan(&b)
	if e == nil {
		v.Attempt = &equipment.PPAttempt{}
		if json.Unmarshal([]byte(b), v.Attempt) != nil {
			return v, equipment.Unavailable
		}
	} else if e != sql.ErrNoRows {
		return v, equipment.Unavailable
	}
	return v, equipment.OK
}
func (s *Store) PPSession(ctx context.Context, company string, in equipment.PPInput) (equipment.PPView, equipment.Code) {
	v := equipment.PPView{}
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return v, equipment.Changed
	}
	if s.checkActive() != nil {
		return v, equipment.Unavailable
	}
	if _, c := ppMeta(ctx, s.unit, in.DeviceID, in.ObservationID); c != equipment.OK {
		return v, c
	}
	var b string
	query := "WITH " + ppClientCatalogSQL + " SELECT json_set(r.row_json,'$.client',COALESCE(" + ppClientColumn +
		",'')) FROM pppoe_row_values r" + ppJoinClients + " WHERE r.observation_id=? AND r.row_id=?"
	if s.unit.QueryRowContext(ctx, query, in.DeviceID, in.ObservationID, in.RowID).Scan(&b) != nil {
		return v, equipment.ObservationMissing
	}
	var r equipment.PPRow
	if json.Unmarshal([]byte(b), &r) != nil {
		return v, equipment.Unavailable
	}
	if r.State == "" {
		r.State = "ONLINE"
	}
	v.Rows = []equipment.PPRow{r}
	return v, equipment.OK
}

const ppReferenceProjection = "SELECT r.id,r.observation_id,r.created_at,o.row_count FROM pppoe_references r JOIN pppoe_observations o ON o.id=r.observation_id "

func scanPPReference(row interface{ Scan(...any) error }) (equipment.PPReference, error) {
	var ref equipment.PPReference
	err := row.Scan(&ref.ID, &ref.ObservationID, &ref.Created, &ref.Count)
	return ref, err
}

func (s *Store) SavePPReference(ctx context.Context, company string, in equipment.PPInput, stamp string) (equipment.PPView, equipment.Code) {
	v := equipment.PPView{}
	c := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		entity, known, c := ppReceipt(ctx, tx, in.Operation, stamp)
		if c != equipment.OK {
			v.Reason = "operation_receipts"
			return c
		}
		if known {
			v.Entity = entity
			ref, err := scanPPReference(tx.QueryRowContext(ctx, ppReferenceProjection+"WHERE r.id=? AND r.device_id=?", entity, in.DeviceID))
			if err == nil {
				v.Reference = &ref
				v.Effect = "committed"
			} else if err == sql.ErrNoRows {
				v.Effect = "removed"
			} else {
				return equipment.Unavailable
			}
			return equipment.OK
		}
		o, c := ppMeta(ctx, tx, in.DeviceID, in.ObservationID)
		if c != equipment.OK {
			return c
		}
		var n int
		if tx.QueryRowContext(ctx, "SELECT count(*) FROM equipment_operations WHERE entity=? AND stamp LIKE 'ppref:%'", in.ReferenceID).Scan(&n) != nil {
			return equipment.Unavailable
		}
		if n > 0 {
			return equipment.Revision
		}
		ref, e := scanPPReference(tx.QueryRowContext(ctx, ppReferenceProjection+"WHERE r.device_id=? AND r.scope=? AND r.observation_id=?", in.DeviceID, equipment.PPScope, o.ID))
		if e == sql.ErrNoRows {
			if tx.QueryRowContext(ctx, "SELECT count(*) FROM pppoe_references WHERE device_id=?", in.DeviceID).Scan(&n) != nil {
				return equipment.Unavailable
			}
			if n >= equipment.PPReferenceDevice {
				v.Reason = "references_device"
				return equipment.Limit
			}
			if tx.QueryRowContext(ctx, "SELECT count(*) FROM pppoe_references").Scan(&n) != nil {
				return equipment.Unavailable
			}
			if n >= equipment.PPReferenceCompany {
				v.Reason = "references_company"
				return equipment.Limit
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO pppoe_references VALUES(?,?,?,?,?)", in.ReferenceID, in.DeviceID, equipment.PPScope, o.ID, in.SavedAt); e != nil {
				return equipment.Unavailable
			}
			ref, e = scanPPReference(tx.QueryRowContext(ctx, ppReferenceProjection+"WHERE r.id=? AND r.device_id=?", in.ReferenceID, in.DeviceID))
			if e != nil {
				return equipment.Unavailable
			}
		} else if e != nil {
			return equipment.Unavailable
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO equipment_operations VALUES(?,?,?)", in.Operation, stamp, ref.ID); e != nil {
			return equipment.Unavailable
		}
		v.Reference = &ref
		v.Effect = "committed"
		return equipment.OK
	})
	return v, c
}
func (s *Store) PPReferences(ctx context.Context, company string, in equipment.PPInput) (equipment.PPView, equipment.Code) {
	v := equipment.PPView{References: []equipment.PPReference{}}
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return v, equipment.Changed
	}
	if s.checkActive() != nil {
		return v, equipment.Unavailable
	}
	rows, e := s.unit.QueryContext(ctx, ppReferenceProjection+"WHERE r.device_id=? ORDER BY r.created_at,r.id LIMIT ? OFFSET ?", in.DeviceID, equipment.PageSize, in.Offset)
	if e != nil {
		return v, equipment.Unavailable
	}
	defer rows.Close()
	for rows.Next() {
		r, err := scanPPReference(rows)
		if err != nil {
			return v, equipment.Unavailable
		}
		v.References = append(v.References, r)
	}
	if rows.Err() != nil {
		return v, equipment.Unavailable
	}
	v.Total = len(v.References)
	return v, equipment.OK
}
func (s *Store) DeletePPReference(ctx context.Context, company string, in equipment.PPInput, stamp string) (equipment.PPView, equipment.Code) {
	v := equipment.PPView{}
	c := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		entity, known, c := ppReceipt(ctx, tx, in.Operation, stamp)
		if c != equipment.OK {
			v.Reason = "operation_receipts"
			return c
		}
		if known {
			v.Entity = entity
			v.Effect = "removed"
			return equipment.OK
		}
		var id string
		if tx.QueryRowContext(ctx, "SELECT id FROM pppoe_references WHERE id=? AND device_id=?", in.ReferenceID, in.DeviceID).Scan(&id) != nil {
			return equipment.ObservationMissing
		}
		if _, e := tx.ExecContext(ctx, "DELETE FROM pppoe_references WHERE id=? AND device_id=?", id, in.DeviceID); e != nil {
			return equipment.Unavailable
		}
		if _, e := tx.ExecContext(ctx, "INSERT INTO equipment_operations VALUES(?,?,?)", in.Operation, stamp, id); e != nil {
			return equipment.Unavailable
		}
		if ppGC(ctx, tx) != nil {
			return equipment.Unavailable
		}
		v.Entity = id
		v.Effect = "removed"
		return equipment.OK
	})
	return v, c
}

var _ equipment.PPStore = (*Store)(nil)
