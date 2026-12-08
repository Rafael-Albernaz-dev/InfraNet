package storage

import (
	"context"
	"database/sql"
	"infradesktop/internal/modules/pulse"
	"time"
)

const pulseGCInterval = 5 * time.Minute

func snapHasEvents(snap pulse.Snapshot) bool {
	return pulse.NetworkEventKind(snap.Network) != "" ||
		!snap.EdgeDownSince.IsZero() || !snap.GatewayDownSince.IsZero() || len(snap.Bursts) > 0
}

func (s *Store) pulseGCDue(at time.Time) bool {
	return s.lastPulseGC.IsZero() || at.Sub(s.lastPulseGC) >= pulseGCInterval || at.Before(s.lastPulseGC)
}

func (s *Store) maybePulseHistoryGC(ctx context.Context, tx *sql.Tx, at time.Time) error {
	if !s.pulseGCDue(at) {
		return nil
	}
	if err := pulseHistoryGC(ctx, tx, at); err != nil {
		return err
	}
	s.lastPulseGC = at
	return nil
}

func savePresenceTx(
	ctx context.Context, unit *Store, tx *sql.Tx, snap pulse.Snapshot, at time.Time,
) (map[string]cachedPresence, bool, error) {
	updates := map[string]cachedPresence{}
	var pingStmt *sql.Stmt
	defer func() {
		if pingStmt != nil {
			pingStmt.Close()
		}
	}()
	for id, value := range snap.Devices {
		entry := unit.presenceCache[id]
		changed, next, err := savePresenceCached(ctx, tx, id, value, at, entry)
		if err != nil {
			return nil, false, err
		}
		pingChanged, err := recordPresencePingBucket(ctx, tx, id, value, &next)
		if err != nil {
			return nil, false, err
		}
		changed = changed || pingChanged
		if unit.collector {
			pingChanged, pingErr := saveCollectorPingCached(ctx, tx, &pingStmt, id, value, &next)
			if pingErr != nil {
				return nil, false, pingErr
			}
			changed = changed || pingChanged
		}
		if changed {
			updates[id] = next
		}
	}
	if !unit.eventsClean || snapHasEvents(snap) {
		if err := reconcilePresenceEvents(ctx, tx, snap, at); err != nil {
			return nil, false, err
		}
	}
	ranGC := unit.pulseGCDue(at)
	if ranGC {
		if err := pulseHistoryGC(ctx, tx, at); err != nil {
			return nil, false, err
		}
	}
	return updates, ranGC, nil
}

func recordPresencePingBucket(
	ctx context.Context, tx *sql.Tx, id string, value pulse.DeviceStatus, entry *cachedPresence,
) (bool, error) {
	at := value.ScheduledAt
	if at.IsZero() {
		at = value.CheckedAt
	}
	sample := value.ProbeSample
	bucket := bucketFloor(at, 10)
	if value.CheckedAt.IsZero() || sample.Outcome == pulse.ProbeUnavailable ||
		(entry.hasSeriesPing && bucket == entry.seriesPingBucket) {
		return false, nil
	}
	replied := sample.Outcome == pulse.Reply || (sample.Outcome == "" && value.LastReply.Equal(value.CheckedAt))
	var rttMS *float64
	if replied && sample.RTT > 0 {
		v := float64(sample.RTT) / float64(time.Millisecond)
		rttMS = &v
	}
	if err := upsertPingBucket(ctx, tx, id, at, rttMS, replied); err != nil {
		return false, err
	}
	entry.hasSeriesPing, entry.seriesPingBucket = true, bucket
	return true, nil
}

func savePresenceCached(
	ctx context.Context, tx *sql.Tx, id string, value pulse.DeviceStatus, at time.Time, entry cachedPresence,
) (bool, cachedPresence, error) {
	if entry.savedAt != 0 {
		prev := pulse.DeviceStatus{Address: entry.address, State: pulse.State(entry.state)}
		if !pulse.PresenceDue(prev, value, time.Unix(entry.savedAt, 0), at) {
			return false, entry, nil
		}
	}
	if err := savePresence(ctx, tx, id, value, at); err != nil {
		return false, entry, err
	}
	entry.address, entry.state, entry.savedAt = value.Address, string(value.State), at.Unix()
	return true, entry, nil
}

func saveCollectorPingCached(
	ctx context.Context, tx *sql.Tx, stmt **sql.Stmt, id string, value pulse.DeviceStatus, entry *cachedPresence,
) (bool, error) {
	bucket, ok, valid := collectorPingBucket(value)
	if !valid {
		return false, nil
	}
	if entry.hasPing && entry.pingBucket == bucket && entry.pingSuccess == ok {
		return false, nil
	}
	if *stmt == nil {
		prepared, err := tx.PrepareContext(ctx, collectorSampleInsertSQL)
		if err != nil {
			return false, err
		}
		*stmt = prepared
	}
	// ignored: duplicate sampling in the same interval is intentionally idempotent.
	if _, err := (*stmt).ExecContext(ctx, "ping", id, bucket, ok); err != nil {
		return false, err
	}
	entry.hasPing, entry.pingBucket, entry.pingSuccess = true, bucket, ok
	return true, nil
}

func reconcilePresenceEvents(ctx context.Context, tx *sql.Tx, snap pulse.Snapshot, at time.Time) error {
	if err := reconcileNetworkEvents(ctx, tx, snap, at); err != nil {
		return err
	}
	if err := reconcileConnectivityEvents(ctx, tx, snap, at); err != nil {
		return err
	}
	return reconcileBurstEvents(ctx, tx, snap.Bursts, at)
}

func applyPresenceCache(unit *Store, updates map[string]cachedPresence, snap pulse.Snapshot, at time.Time, ranGC bool) {
	if unit.presenceCache == nil {
		unit.presenceCache = make(map[string]cachedPresence, len(updates))
	}
	for id, entry := range updates {
		unit.presenceCache[id] = entry
	}
	unit.eventsClean = !snapHasEvents(snap)
	if ranGC {
		unit.lastPulseGC = at
	}
}
