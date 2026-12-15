package storage

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func (s *Store) ReadCollectorHealth(ctx context.Context, company string, now time.Time) (pulse.CollectorHealth, equipment.Code) {
	path, code := s.resolveCompanyReadPath(ctx, company)
	if code != equipment.OK {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	roDB, err := openReadOnlyCompanyDB(path)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	defer roDB.Close()

	if now.IsZero() {
		now = time.Now().UTC()
	}
	end := now.Unix()
	start24 := now.Add(-pulse.ReadHealthCoverageWindow).Unix()

	// Counts and evidence must describe the same snapshot while the collector writes.
	tx, err := roDB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	defer tx.Rollback()
	rows, err := loadHealthDeviceRows(ctx, tx)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	samples, err := loadDeviceSampleStats(ctx, tx, start24, end)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	attempts, err := loadDeviceAttemptStats(ctx, tx, start24)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}

	in := healthAssemblyInput{
		now:  now,
		rows: rows, samples: samples, attempts: attempts,
		start24: start24, end: end,
	}
	out := assembleCollectorHealth(in)
	if err := explainMetricGaps(ctx, tx, in, &out); err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	out.Server.DBBytes = companyDBSize(s.dir, company)
	return out, equipment.OK
}

func (s *Store) resolveCompanyReadPath(ctx context.Context, company string) (string, equipment.Code) {
	unit, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if unit.unit == nil || unit.unitID != company {
		return "", equipment.Changed
	}
	if unit.checkActive() != nil {
		return "", equipment.Unavailable
	}
	path, err := s.unitPath(company)
	if err != nil {
		return "", equipment.Unavailable
	}
	return path, equipment.OK
}

func openReadOnlyCompanyDB(path string) (*sql.DB, error) {
	return openReadOnlyCompanyDBWithTimeout(path, 5000)
}

func openReadOnlyCompanyDBWithTimeout(path string, busyMillis int64) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro&_pragma=busy_timeout("+strconv.FormatInt(busyMillis, 10)+")&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

type healthDeviceRow struct {
	id, name, address, role, credID, groupID string
	policy                                   equipment.PulsePolicy
	credRev                                  uint64
	presenceState, lastOnlineAt              string
	lastSuccessAt, lastFault                 string
	refusedRev                               uint64
	refusedFault                             string
	openFailing                              bool
	openFailCount                            int
	openFailError                            string
}

func loadHealthDeviceRows(ctx context.Context, db queryer) ([]healthDeviceRow, error) {
	var st equipment.State
	if err := loadPulsePolicies(ctx, db, &st); err != nil {
		return nil, err
	}
	if err := loadEquipmentGroups(ctx, db, &st); err != nil {
		return nil, err
	}
	const query = `
  SELECT d.id,COALESCE(d.group_id,''), d.name, d.address, d.role, COALESCE(d.credential_id,''),
		       COALESCE(c.revision, 0),
		       COALESCE(p.state,''), COALESCE(p.last_online_at,''),
		       COALESCE(rs.last_success_at,''), COALESCE(rs.last_fault,''),
		       COALESCE(rs.refused_cred_rev,0), COALESCE(rs.refused_fault,''),
		       COALESCE(ev.count, 0), COALESCE(ev.after_value, '')
		FROM devices d
		LEFT JOIN credentials c ON c.id = d.credential_id
		LEFT JOIN device_presence p ON p.device_id = d.id
		LEFT JOIN collector_read_state rs ON rs.device_id = d.id
		LEFT JOIN device_pulse_events ev ON ev.device_id = d.id AND ev.kind = 'READ_FAILING' AND ev.ended_at = ''
		WHERE d.active = 1 AND COALESCE(d.trashed_at,'') = '' AND COALESCE(d.purged_at,'') = ''`
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []healthDeviceRow{}
	for rows.Next() {
		var r healthDeviceRow
		if err = rows.Scan(
			&r.id, &r.groupID, &r.name, &r.address, &r.role, &r.credID, &r.credRev,
			&r.presenceState, &r.lastOnlineAt,
			&r.lastSuccessAt, &r.lastFault,
			&r.refusedRev, &r.refusedFault,
			&r.openFailCount, &r.openFailError,
		); err != nil {
			return nil, err
		}
		r.policy = st.ResolvePulsePolicy(r.id, r.groupID).Effective
		r.openFailing = r.openFailCount > 0
		out = append(out, r)
	}
	return out, rows.Err()
}

type healthAssemblyInput struct {
	now          time.Time
	rows         []healthDeviceRow
	samples      map[string]*deviceSampleStat
	attempts     map[string]*deviceAttemptStat
	start24, end int64
}

func assembleCollectorHealth(in healthAssemblyInput) pulse.CollectorHealth {
	out := pulse.CollectorHealth{MeasuredAt: equipment.PPTime(in.now), Devices: make([]pulse.DeviceReadHealth, 0, len(in.rows))}
	for _, r := range in.rows {
		st := in.samples[r.id]
		pingSlots := expectedSamples(in.start24, in.end, 10, r.policy.PingSeconds)
		metricSlots := expectedSamples(in.start24, in.end, 60, r.policy.ReadSeconds)
		if st != nil && st.inPingCohort {
			addCoverage(&out.Ping24h, pingSlots, st.pingFound, st.pingOK)
		}
		if st != nil && st.inMetricCohort && r.credID != "" {
			addCoverage(&out.Metric24h, metricSlots, st.metricFound, st.metricOK)
		}
		dev := buildDeviceReadHealth(r, st, in.attempts[r.id], pingSlots, metricSlots)
		switch dev.Status {
		case pulse.ReadHealthFailing:
			out.FailingCount++
		case pulse.ReadHealthNoAccess:
			out.NoAccessCount++
		case pulse.ReadHealthOffline:
			out.OfflineCount++
		}
		if dev.SlowestMS > out.SlowestMS {
			out.SlowestMS = dev.SlowestMS
			out.SlowestDevice = dev.Name
		}
		out.Devices = append(out.Devices, dev)
	}
	sort.Slice(out.Devices, func(i, j int) bool {
		return strings.ToLower(out.Devices[i].Name) < strings.ToLower(out.Devices[j].Name)
	})
	return out
}

// Stored samples keep their original 10/60 second buckets, even with a slower policy.
func expectedSamples(start, end, bucket int64, seconds int) int64 {
	first, after, _ := pulse.SampleCoverageSlots(start, end, bucket) // ignored: use the configured interval within complete buckets.
	return (after - first) / max(bucket, int64(seconds))
}

func addCoverage(w *pulse.CoverageWindow, slots, found, success int64) {
	w.Expected += max(slots, found)
	w.Found += found
	w.Successes += success
	w.Gaps += max(0, slots-found)
}

func buildDeviceReadHealth(
	r healthDeviceRow,
	st *deviceSampleStat,
	att *deviceAttemptStat,
	pingSlots, metricSlots int64,
) pulse.DeviceReadHealth {
	name := strings.TrimSpace(r.name)
	if name == "" {
		name = r.address
	}
	dev := pulse.DeviceReadHealth{
		DeviceID: r.id,
		Name:     name,
		Role:     r.role,
		Status:   classifyDeviceReadHealth(r),
	}
	dev.PingOnly = r.credID == ""
	applyDeviceCoverage(&dev, st, pingSlots, metricSlots)
	if dev.Status == pulse.ReadHealthOffline {
		dev.LastReadAt = r.lastOnlineAt
		return dev
	}
	if dev.Status == pulse.ReadHealthNoAccess {
		dev.LastReadAt = r.lastSuccessAt
		dev.CommonError = pulse.ReadFault(r.refusedFault)
		return dev
	}
	dev.LastReadAt = r.lastSuccessAt
	applyDeviceAttempts(&dev, r, att)
	return dev
}

func classifyDeviceReadHealth(r healthDeviceRow) pulse.ReadHealthStatus {
	if pulse.State(r.presenceState) == pulse.Offline {
		return pulse.ReadHealthOffline
	}
	if r.credID == "" {
		return pulse.ReadHealthPingOnly
	}
	if r.refusedFault != "" && r.refusedRev == r.credRev {
		return pulse.ReadHealthNoAccess
	}
	if r.openFailing {
		return pulse.ReadHealthFailing
	}
	return pulse.ReadHealthOK
}

func applyDeviceCoverage(dev *pulse.DeviceReadHealth, st *deviceSampleStat, pingSlots, metricSlots int64) {
	if st == nil {
		return
	}
	if dev.PingOnly {
		expected := st.pingFound
		if st.inPingCohort && pingSlots > expected {
			expected = pingSlots
		}
		if expected > 0 {
			dev.HasSuccess24h = st.pingFound > 0
			dev.Success24hPct = pulse.CoveragePercent(st.pingOK, st.pingFound)
			dev.HasGaps24h = true
			dev.Gaps24h = max(int64(0), expected-st.pingFound)
		}
		return
	}
	expected := st.metricFound
	if st.inMetricCohort && metricSlots > expected {
		expected = metricSlots
	}
	if expected > 0 {
		dev.HasSuccess24h = true
		dev.Success24hPct = pulse.CoveragePercent(st.metricOK, expected)
		dev.HasGaps24h = true
		dev.Gaps24h = max(int64(0), expected-st.metricFound)
	}
}

func applyDeviceAttempts(dev *pulse.DeviceReadHealth, r healthDeviceRow, att *deviceAttemptStat) {
	if att != nil {
		dev.SlowestMS = att.slowestMS
	}
	if r.openFailing {
		dev.CommonError = pulse.ReadFault(r.openFailError)
		dev.CommonErrorCount = r.openFailCount
		dev.CommonErrorWindow = "12h"
		return
	}
	if att != nil && att.err24Count > 0 {
		dev.CommonError = pulse.ReadFault(att.err24Fault)
		dev.CommonErrorCount = att.err24Count
		dev.CommonErrorWindow = "24h"
	}
}

func companyDBSize(dir, company string) int64 {
	if dir == "" || company == "" {
		return 0
	}
	var total int64
	base := filepath.Join(dir, "companies", company+".db")
	for _, p := range []string{base, base + "-wal"} {
		if info, err := os.Stat(p); err == nil {
			total += info.Size()
		}
	}
	return total
}
