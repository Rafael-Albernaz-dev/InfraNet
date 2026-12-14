package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
	"infradesktop/internal/modules/pulse"
	"time"
)

func (s *Store) SavePulseReading(ctx context.Context, company string, target equipment.PPTarget, reading pulse.Reading) equipment.Code {
	original := reading.Observation
	reading.Observation = clonePPPublication(original)
	request := companyWrite{run: func(ctx context.Context, unit *Store, tx *companyWriteTx) companyWriteResult {
		code := unit.savePulseReadingTx(ctx, tx, target, reading)
		return companyWriteResult{code: code}
	}}
	if reading.Observation == nil {
		request.readDeviceID = target.Device.ID
	}
	code := s.submitCompanyWrite(ctx, company, request).code
	if code == equipment.OK && original != nil {
		*original = *reading.Observation
	}
	return code
}

func (s *Store) savePulseReadingTx(
	ctx context.Context, tx *companyWriteTx, target equipment.PPTarget, reading pulse.Reading,
) equipment.Code {
	if code := tx.verifyTarget(ctx, target); code != equipment.OK {
		return code
	}
	if err := recordBoot(ctx, tx, target.Device.ID, reading.At, reading.Uptime); err != nil {
		return equipment.Unavailable
	}
	if err := recordIdentity(ctx, tx, target.Device.ID, reading); err != nil {
		return equipment.Unavailable
	}
	if target.Device.Role == equipment.RoleAP {
		if err := recordAPClients(ctx, tx.Tx, target.Device.ID, reading); err != nil {
			return equipment.Unavailable
		}
	}
	if reading.Observation != nil {
		if code := s.savePPCollection(ctx, tx.Tx, reading.Observation); code != equipment.OK {
			return code
		}
	}
	if reading.Log != nil {
		if err := saveDeviceLogTx(ctx, tx.Tx, target.Device.ID, *reading.Log, reading.At); err != nil {
			return equipment.Unavailable
		}
	}
	return s.finishPulseReadingTx(ctx, tx, target, reading)
}

func (s *Store) finishPulseReadingTx(
	ctx context.Context, tx *companyWriteTx, target equipment.PPTarget, reading pulse.Reading,
) equipment.Code {
	if err := persistReadingBuckets(ctx, tx.Tx, tx, target.Device, reading); err != nil {
		return equipment.Unavailable
	}
	if err := s.maybePulseHistoryGC(ctx, tx.Tx, reading.At); err != nil {
		return equipment.Unavailable
	}
	if err := recordPulseReadSuccess(ctx, tx, target, reading); err != nil {
		return equipment.Unavailable
	}
	if !s.collector {
		return equipment.OK
	}
	sample := collectorSample{"metric", target.Device.ID, reading.At, 60, true}
	if err := saveCollectorSample(ctx, tx, sample); err != nil {
		return equipment.Unavailable
	}
	if err := s.maybePruneCollectorSamples(ctx, tx.Tx, reading.At); err != nil {
		return equipment.Unavailable
	}
	return equipment.OK
}

func recordBoot(ctx context.Context, tx collectionQueries, device string, at time.Time, uptime time.Duration) error {
	if at.IsZero() || uptime < 0 {
		return nil
	}
	boot := pulse.BootTime(at, uptime)
	var saved string
	err := tx.QueryRowContext(ctx, "SELECT boot_at FROM device_boot_checkpoint WHERE device_id=?", device).Scan(&saved)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil {
		previous, err := time.Parse(time.RFC3339Nano, saved)
		if err != nil {
			return err
		}
		if !pulse.Rebooted(previous, boot) {
			return nil
		}
		row := equipment.PPReadRow{Kind: "reboot", At: equipment.PPTime(boot), SourceAt: saved}
		body, err := json.Marshal(row)
		if err != nil {
			return err
		}
		// ignored: Only the SQL error is consumed; the result carries no required domain value.
		// ignored: Only the SQL error is needed; no result value is consumed.
		if _, err = tx.ExecContext(ctx, "INSERT OR IGNORE INTO device_equipment_events VALUES(?,?,?,?,?,?)",
			device, row.At, boot.Unix(), "reboot", "", string(body)); err != nil {
			return err
		}
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx, "INSERT INTO device_boot_checkpoint VALUES(?,?) ON CONFLICT(device_id) DO UPDATE "+
		"SET boot_at=excluded.boot_at", device, equipment.PPTime(boot))
	return err
}

func recordIdentity(ctx context.Context, tx collectionQueries, device string, reading pulse.Reading) error {
	var firmware, identity, model, serial, stamp string
	err := tx.QueryRowContext(ctx,
		"SELECT firmware,identity,model,serial,at FROM device_identity_checkpoint WHERE device_id=?",
		device).Scan(&firmware, &identity, &model, &serial, &stamp)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil {
		previous, parseErr := time.Parse(time.RFC3339Nano, stamp)
		if parseErr != nil {
			return parseErr
		}
		if !reading.At.After(previous) {
			return nil
		}
		before := pulse.Identity{Firmware: firmware, Name: identity, Model: model, Serial: serial}
		after := pulse.Identity{Firmware: reading.Firmware, Name: reading.Identity, Model: reading.Model, Serial: reading.Serial}
		for _, v := range pulse.IdentityChanges(before, after) {
			// ignored: Only the SQL error is needed; no result value is consumed.
			if _, err = tx.ExecContext(ctx, "INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at,before_value,"+
				"after_value) VALUES(?,?,?,?,?,?)",
				device, v.Kind, equipment.PPTime(reading.At), equipment.PPTime(reading.At), v.Before, v.After); err != nil {
				return err
			}
		}
	}
	// ignored: Only the SQL error is needed; no result value is consumed.
	_, err = tx.ExecContext(ctx, `INSERT INTO device_identity_checkpoint(device_id,firmware,identity,model,at,serial)
 VALUES(?,?,?,?,?,?) ON CONFLICT(device_id) DO UPDATE SET
 at=excluded.at,firmware=CASE WHEN excluded.firmware='' THEN firmware ELSE excluded.firmware END,
 identity=CASE WHEN excluded.identity='' THEN identity ELSE excluded.identity END,
 model=CASE WHEN excluded.model='' THEN model ELSE excluded.model END,
 serial=CASE WHEN excluded.serial='' THEN serial ELSE excluded.serial END`,
		device, reading.Firmware, reading.Identity, reading.Model, equipment.PPTime(reading.At), reading.Serial)
	return err
}

func (s *Store) MarkPulseGap(ctx context.Context, company string, target equipment.PPTarget, at time.Time) equipment.Code {
	return s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		if code := verifyMonitoringSaveTarget(ctx, tx, target.Device, target.Credential.Metadata.Revision); code != equipment.OK {
			return code
		}
		// ignored: Only the SQL error is consumed; the result carries no required domain value.
		// ignored: Only the SQL error is needed; no result value is consumed.
		_, err := tx.ExecContext(ctx, `INSERT INTO session_collection_checkpoint VALUES(?, '', ?) ON CONFLICT(device_id) DO UPDATE SET
 gap_start=CASE WHEN gap_start='' THEN CASE WHEN last_success='' THEN excluded.gap_start ELSE last_success END ELSE gap_start END`,
			target.Device.ID,
			equipment.PPTime(at))
		if err != nil {
			return equipment.Unavailable
		}
		return equipment.OK
	})
}

func recordManualPulse(ctx context.Context, tx *sql.Tx, d equipment.Device) error {
	r := d.Result
	if r == nil || r.At == "" {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, r.At)
	if err != nil {
		return err
	}
	if r.UptimeNS != nil {
		if err = recordBoot(ctx, tx, d.ID, at, time.Duration(*r.UptimeNS)); err != nil {
			return err
		}
	}
	return recordIdentity(ctx, tx, d.ID, pulse.Reading{At: at, Identity: r.Identity, Firmware: r.Version, Model: r.Board})
}

func readRestartSummary(ctx context.Context, db queryer, device string, now time.Time) (equipment.PPReadRow, error) {
	var seven, thirty uint64
	var last string
	err := db.QueryRowContext(ctx, `SELECT COALESCE(sum(CASE WHEN at>=? THEN 1 ELSE 0 END),0),
 COALESCE(sum(CASE WHEN at>=? THEN 1 ELSE 0 END),0),COALESCE(max(stamp),'')
 FROM device_equipment_events WHERE device_id=? AND kind='reboot'`,
		now.Add(-7*24*time.Hour).Unix(),
		now.Add(-30*24*time.Hour).Unix(),
		device).Scan(&seven,
		&thirty,
		&last)
	return equipment.PPReadRow{Kind: "restarts", Used: &seven, Size: &thirty, At: equipment.PPTime(now), SourceAt: last}, err
}

func persistReadingMonitoringSeries(
	ctx context.Context, tx *sql.Tx, dev equipment.Device, r pulse.Reading,
) error {
	return persistReadingBuckets(ctx, tx, tx, dev, r)
}

func persistReadingBuckets(
	ctx context.Context, tx *sql.Tx, queries collectionQueries, dev equipment.Device, r pulse.Reading,
) error {
	if r.At.IsZero() {
		return nil
	}
	b60 := bucketFloor(r.At, 60)
	if r.Observation != nil {
		w := sessionBucketWrite{deviceID: dev.ID, resolution: 60, bucket: b60, online: r.Observation.Online}
		if err := upsertSessionBucket(ctx, tx, w); err != nil {
			return err
		}
	}
	if err := persistReadingHealth(ctx, queries, dev.ID, r, b60); err != nil {
		return err
	}
	wirelessKbps, err := persistReadingInterfaces(ctx, tx, dev.ID, r)
	if err != nil {
		return err
	}
	return persistReadingAPRadio(ctx, tx, dev, r, wirelessKbps)
}

func persistReadingHealth(ctx context.Context, tx collectionQueries, devID string, r pulse.Reading, b60 int64) error {
	if r.Health != nil {
		hs := healthSampleFromDeviceHealth(r.Health)
		if err := upsertHealthBucket(ctx, tx, devID, 60, b60, hs); err != nil {
			return err
		}
		return detectHealthSpikeEvent(ctx, tx, devID, r.At, hs)
	}
	if r.CPU > 0 {
		v := int64(r.CPU) * 10
		return upsertHealthBucket(ctx, tx, devID, 60, b60, HealthSample{CPUX10: &v})
	}
	return nil
}

func persistReadingInterfaces(ctx context.Context, tx *sql.Tx, devID string, r pulse.Reading) (*int64, error) {
	if len(r.Interfaces) == 0 {
		return nil, nil
	}
	ifaces := make([]monitoring.InterfaceSample, 0, len(r.Interfaces))
	for _, c := range r.Interfaces {
		ifaces = append(ifaces, monitoring.InterfaceSample{
			Name: c.Name, Kind: c.Kind, Running: c.Running, Disabled: c.Disabled,
			RxBytes: c.RxBytes, TxBytes: c.TxBytes, RxErrors: c.RxErrors, TxErrors: c.TxErrors,
			LastLinkUp: c.LastLinkUp,
		})
	}
	return recordDeviceInterfaces(ctx, tx, devID, r.At, ifaces, r.Uptime.Nanoseconds())
}

func persistReadingAPRadio(ctx context.Context, tx *sql.Tx, dev equipment.Device, r pulse.Reading, wirelessKbps *int64) error {
	if r.APRadio != nil {
		clients := make([]APClientState, 0, len(r.APRadio.APClients))
		for _, c := range r.APRadio.APClients {
			clients = append(clients, APClientState{
				IfaceName: c.Interface, MAC: c.MAC, UptimeSec: c.UptimeSec,
				TxBytes: c.TxBytes, RxBytes: c.RxBytes, TxModKbps: c.TxModKbps, RxModKbps: c.RxModKbps,
				SignalX10: c.SignalX10, CCQX10: c.CCQX10, AirtimeX10: c.AirtimeX10,
			})
		}
		return recordAPRadioBuckets(ctx, tx, dev.ID, r.At, APRadioSample{
			Clients: r.APRadio.Clients, SigX10: r.APRadio.SigX10, NoiseX10: r.APRadio.NoiseX10,
			CCQX10: r.APRadio.CCQX10, TpKbps: wirelessKbps, CapKbps: r.APRadio.CapKbps,
			APClients: clients,
		})
	}
	if dev.Role == equipment.RoleAP && r.Clients > 0 {
		return upsertSessionBucket(ctx, tx, sessionBucketWrite{
			deviceID: dev.ID, resolution: 60, bucket: bucketFloor(r.At, 60), online: r.Clients,
		})
	}
	return nil
}
