package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/pulse"
)

const collectorSampleRetention = 48 * time.Hour

func saveCollectorPing(ctx context.Context, tx *sql.Tx, id string, value pulse.DeviceStatus) error {
	if value.CheckedAt.IsZero() {
		return nil
	}
	// The probe belongs to its assigned round even when a timeout completes in
	// the next bucket. Its completion still determines reachability.
	at := value.ScheduledAt
	if at.IsZero() {
		at = value.CheckedAt
	}
	return saveCollectorSample(ctx, tx, collectorSample{"ping", id, at, 10, value.LastReply.Equal(value.CheckedAt)})
}

type collectorSample struct {
	kind, device string
	at           time.Time
	cadence      int64
	success      bool
}

func saveCollectorSample(ctx context.Context, tx *sql.Tx, sample collectorSample) error {
	const insert = "INSERT OR IGNORE INTO collector_samples(kind,device_id,at_bucket,success) VALUES(?,?,?,?)"
	bucket := sample.at.Unix() / sample.cadence * sample.cadence
	// ignored: duplicate sampling in the same interval is intentionally idempotent.
	_, err := tx.ExecContext(ctx, insert, sample.kind, sample.device, bucket, sample.success)
	return err
}

func pruneCollectorSamples(ctx context.Context, tx *sql.Tx, now time.Time) error {
	// ignored: no rows can be expired in a fresh collector.
	_, err := tx.ExecContext(ctx, "DELETE FROM collector_samples WHERE at_bucket < ?", now.Add(-collectorSampleRetention).Unix())
	return err
}

func (s *Store) CollectorSamplingStatus(ctx context.Context, now time.Time) (int, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.collector || s.db == nil {
		return s.companySamplingStatus(ctx, now)
	}
	var state access.State
	if err := loadCatalog(ctx, s.db, &state); err != nil {
		return 0, -1
	}
	devices, age := 0, int64(-1)
	for _, company := range state.Companies {
		unit := s.companyLocked(ctx, company.ID)
		if unit.unitID != company.ID {
			continue
		}
		n, elapsed := unit.companySamplingStatus(ctx, now)
		devices += n
		age = max(age, elapsed)
	}
	return devices, age
}

func (s *Store) CollectorCompanySamplingStatus(ctx context.Context, profile string, now time.Time) (int, int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if profile == "" {
		return 0, -1
	}
	unit := s.companyLocked(ctx, profile)
	if unit.unitID != profile {
		return 0, -1
	}
	return unit.companySamplingStatus(ctx, now)
}

func (s *Store) companySamplingStatus(ctx context.Context, now time.Time) (int, int64) {
	if s.unit == nil || s.checkActive() != nil {
		return 0, -1
	}
	var devices int
	var last sql.NullInt64
	if err := s.unit.QueryRowContext(ctx,
		"SELECT count(DISTINCT device_id),max(at_bucket) FROM collector_samples WHERE kind='ping' AND at_bucket>?",
		now.Add(-time.Minute).Unix()).Scan(&devices, &last); err != nil || !last.Valid {
		return 0, -1
	}
	return devices, max(0, now.Unix()-last.Int64)
}
