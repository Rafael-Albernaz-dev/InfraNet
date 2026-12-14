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

	rows, err := loadHealthDeviceRows(ctx, roDB)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	samples, pingCov, metricCov, err := loadDeviceSampleStats(ctx, roDB, start24, end)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}
	attempts, err := loadDeviceAttemptStats(ctx, roDB, start24)
	if err != nil {
		return pulse.CollectorHealth{}, equipment.Unavailable
	}

	out := assembleCollectorHealth(healthAssemblyInput{
		now: now, pingCov: pingCov, metricCov: metricCov,
		rows: rows, samples: samples, attempts: attempts,
		start24: start24, end: end,
	})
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
	id, name, address, role, credID string
	credRev                         uint64
	presenceState, lastOnlineAt     string
	lastSuccessAt, lastFault        string
	refusedRev                      uint64
	refusedFault                    string
	openFailing                     bool
	openFailCount                   int
	openFailError                   string
}

func loadHealthDeviceRows(ctx context.Context, db *sql.DB) ([]healthDeviceRow, error) {
	const query = `
		SELECT d.id, d.name, d.address, d.role, COALESCE(d.credential_id,''),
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
			&r.id, &r.name, &r.address, &r.role, &r.credID, &r.credRev,
			&r.presenceState, &r.lastOnlineAt,
			&r.lastSuccessAt, &r.lastFault,
			&r.refusedRev, &r.refusedFault,
			&r.openFailCount, &r.openFailError,
		); err != nil {
			return nil, err
		}
		r.openFailing = r.openFailCount > 0
		out = append(out, r)
	}
	return out, rows.Err()
}

type healthAssemblyInput struct {
	now                time.Time
	pingCov, metricCov pulse.CoverageWindow
	rows               []healthDeviceRow
	samples            map[string]*deviceSampleStat
	attempts           map[string]*deviceAttemptStat
	start24, end       int64
}

func assembleCollectorHealth(in healthAssemblyInput) pulse.CollectorHealth {
	// ignored: only slot counts are needed for per-device 24h coverage.
	_, _, pingSlots := pulse.SampleCoverageSlots(in.start24, in.end, 10)
	// ignored: only slot counts are needed for per-device 24h coverage.
	_, _, metricSlots := pulse.SampleCoverageSlots(in.start24, in.end, 60)
	out := pulse.CollectorHealth{
		MeasuredAt: equipment.PPTime(in.now),
		Ping24h:    in.pingCov,
		Metric24h:  in.metricCov,
		Devices:    make([]pulse.DeviceReadHealth, 0, len(in.rows)),
	}
	var explainedGaps int64
	for _, r := range in.rows {
		dev := buildDeviceReadHealth(r, in.samples[r.id], in.attempts[r.id], pingSlots, metricSlots)
		switch dev.Status {
		case pulse.ReadHealthFailing:
			out.FailingCount++
		case pulse.ReadHealthNoAccess:
			out.NoAccessCount++
			explainedGaps += dev.Gaps24h
		case pulse.ReadHealthOffline:
			out.OfflineCount++
			explainedGaps += dev.Gaps24h
		}
		if dev.SlowestMS > out.SlowestMS {
			out.SlowestMS = dev.SlowestMS
			out.SlowestDevice = dev.Name
		}
		out.Devices = append(out.Devices, dev)
	}
	out.ExplainedGaps = min(explainedGaps, in.metricCov.Gaps)
	sort.Slice(out.Devices, func(i, j int) bool {
		return strings.ToLower(out.Devices[i].Name) < strings.ToLower(out.Devices[j].Name)
	})
	return out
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
	dev.PingOnly = dev.Status == pulse.ReadHealthPingOnly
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
	applyDeviceCoverage(&dev, st, pingSlots, metricSlots)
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
			dev.HasSuccess24h = true
			dev.Success24hPct = pulse.CoveragePercent(st.pingOK, expected)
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
