package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/pulse"
)

const (
	collectorSampleRetention = 48 * time.Hour
	collectorSampleInsertSQL = "INSERT OR IGNORE INTO collector_samples(kind,device_id,at_bucket,success) VALUES(?,?,?,?)"
)

func collectorPingBucket(value pulse.DeviceStatus) (int64, bool, bool) {
	if value.CheckedAt.IsZero() || value.ProbeSample.Outcome == pulse.ProbeUnavailable {
		return 0, false, false
	}
	at := value.ScheduledAt
	if at.IsZero() {
		at = value.CheckedAt
	}
	return at.Unix() / 10 * 10, value.LastReply.Equal(value.CheckedAt), true
}

func saveCollectorPing(ctx context.Context, tx *sql.Tx, id string, value pulse.DeviceStatus) error {
	bucket, ok, valid := collectorPingBucket(value)
	if !valid {
		return nil
	}
	// ignored: duplicate sampling in the same interval is intentionally idempotent.
	_, err := tx.ExecContext(ctx, collectorSampleInsertSQL, "ping", id, bucket, ok)
	return err
}

type collectorSample struct {
	kind, device string
	at           time.Time
	cadence      int64
	success      bool
}

func saveCollectorSample(ctx context.Context, tx collectionQueries, sample collectorSample) error {
	bucket := sample.at.Unix() / sample.cadence * sample.cadence
	// ignored: duplicate sampling in the same interval is intentionally idempotent.
	_, err := tx.ExecContext(ctx, collectorSampleInsertSQL, sample.kind, sample.device, bucket, sample.success)
	return err
}

func (s *Store) maybePruneCollectorSamples(ctx context.Context, tx *sql.Tx, now time.Time) error {
	if !s.lastSamplePrune.IsZero() && now.Sub(s.lastSamplePrune) < 5*time.Minute && !now.Before(s.lastSamplePrune) {
		return nil
	}
	if err := pruneCollectorSamples(ctx, tx, now); err != nil {
		return err
	}
	s.lastSamplePrune = now
	return nil
}

func pruneCollectorSamples(ctx context.Context, tx *sql.Tx, now time.Time) error {
	// ignored: no rows can be expired in a fresh collector.
	_, err := tx.ExecContext(ctx, "DELETE FROM collector_samples WHERE at_bucket < ?", now.Add(-collectorSampleRetention).Unix())
	return err
}

func (s *Store) CollectorSamplingStatus(ctx context.Context, now time.Time) (int, int64) {
	s.mu.Lock()
	if !s.collector || s.db == nil {
		defer s.mu.Unlock()
		return s.companySamplingStatus(ctx, now)
	}
	var state access.State
	err := loadCatalog(ctx, s.db, &state)
	s.mu.Unlock()
	if err != nil {
		return 0, -1
	}
	devices, age := 0, int64(-1)
	for _, company := range state.Companies {
		n, elapsed := s.CollectorCompanySamplingStatus(ctx, company.ID, now)
		devices += n
		age = max(age, elapsed)
	}
	return devices, age
}

func (s *Store) CollectorCompanySamplingStatus(ctx context.Context, profile string, now time.Time) (int, int64) {
	if profile == "" {
		return 0, -1
	}
	unit, unlock := s.lockCompany(ctx, profile)
	defer unlock()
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
	if err := s.unit.QueryRowContext(ctx, collectorSamplingStatusSQL, now.Add(-time.Minute).Unix()).
		Scan(&devices, &last); err != nil || !last.Valid {
		return 0, -1
	}
	return devices, max(0, now.Unix()-last.Int64)
}

// The primary key starts with kind. Use the covering time index to visit
// only the latest minute while holding the company lock.
const collectorSamplingStatusSQL = `SELECT count(DISTINCT device_id),max(at_bucket)
 FROM collector_samples INDEXED BY collector_samples_retention WHERE kind='ping' AND at_bucket>?`
