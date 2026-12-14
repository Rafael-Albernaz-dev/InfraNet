package storage

import (
	"context"
	"fmt"
	"sort"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
)

func (s *Store) MonitoringLogAnalysis(
	ctx context.Context, company, deviceID, period string,
) (monitoring.LogAnalysisResult, equipment.Code) {
	out := monitoring.LogAnalysisResult{
		DeviceID:      deviceID,
		Period:        period,
		Peaks:         []monitoring.LogPeakRow{},
		Recurrences:   []monitoring.LogRecurrenceRow{},
		LoginFailures: []monitoring.LogLoginFailureRow{},
	}
	s, unlock := s.lockCompany(ctx, company)
	defer unlock()
	if s.unit == nil || s.unitID != company {
		return out, equipment.Changed
	}
	// ignored: Only role and existence are needed for log analysis.
	role, _, exists, err := (monitoringQuery{s.unit}).deviceRoleFamily(ctx, deviceID)
	if err != nil {
		return out, equipment.Unavailable
	}
	if !exists {
		return out, equipment.Invalid
	}
	isAP := role == string(equipment.RoleAP)
	if period != "24h" && period != "7d" && period != "30d" {
		period = "24h"
	}
	out.Period = period
	out.Categories = monitoring.DefaultLogCategories(isAP)
	now := monitoringNow().UTC()
	span, bucketSec := logPeriodSpan(period)
	from := now.Add(-span)
	baselineFrom := now.Add(-7 * 24 * time.Hour)
	queryFrom := from
	if baselineFrom.Before(queryFrom) {
		queryFrom = baselineFrom
	}
	lines, err := s.fetchLogLinesForAnalysis(ctx, deviceID, queryFrom)
	if err != nil {
		return out, equipment.Unavailable
	}
	agg := aggregateLogAnalysis(lines, from, now, bucketSec, isAP)
	out.Categories = agg.categories
	out.Bars = agg.bars
	out.Peaks = agg.peaks
	out.Recurrences = agg.recurrences
	out.LoginFailures = agg.loginFailures
	if isAP {
		out.CPEDisconnects = agg.cpeDisconnects
	}
	return out, equipment.OK
}

func logPeriodSpan(period string) (time.Duration, int64) {
	switch period {
	case "7d":
		return 7 * 24 * time.Hour, 86400
	case "30d":
		return 30 * 24 * time.Hour, 86400
	default:
		return 24 * time.Hour, 3600
	}
}

type rawLogLine struct {
	at       time.Time
	category string
	message  string
}

func (s *Store) fetchLogLinesForAnalysis(ctx context.Context, deviceID string, since time.Time) ([]rawLogLine, error) {
	rows, err := s.unit.QueryContext(ctx,
		`SELECT at, category, message FROM device_log_lines
		 WHERE device_id=? AND last_at>=? ORDER BY at ASC LIMIT 50000`,
		deviceID, equipment.PPTime(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []rawLogLine{}
	for rows.Next() {
		var seenStr, cat, msg string
		if rows.Scan(&seenStr, &cat, &msg) != nil {
			continue
		}
		t, err := time.Parse(time.RFC3339Nano, seenStr)
		if err != nil {
			continue
		}
		out = append(out, rawLogLine{at: t.UTC(), category: cat, message: msg})
	}
	return out, rows.Err()
}

type logAggResult struct {
	categories     []monitoring.LogCategoryTotal
	bars           []monitoring.LogBarBucket
	peaks          []monitoring.LogPeakRow
	recurrences    []monitoring.LogRecurrenceRow
	loginFailures  []monitoring.LogLoginFailureRow
	cpeDisconnects []monitoring.LogCPEDisconnectRow
}

func aggregateLogAnalysis(lines []rawLogLine, from, now time.Time, bucketSec int64, isAP bool) logAggResult {
	cats := monitoring.DefaultLogCategories(isAP)
	catIdx := map[string]int{}
	for i, c := range cats {
		catIdx[c.Key] = i
	}
	bars := initLogBars(from, now, bucketSec)
	barIdx := map[int64]int{}
	for i, b := range bars {
		barIdx[b.At] = i
	}
	// Baseline hourly counts over last 7 days by (hourOfDay, catKey)
	baseHour := map[[2]string]int{}
	curHour := map[[2]string]int{}
	curHourSample := map[[2]string]string{}
	recMap := map[string]*monitoring.LogRecurrenceRow{}
	loginMap := map[string]*monitoring.LogLoginFailureRow{}
	cpeMap := map[string]*cpeDiscAgg{}
	cut24 := now.Add(-24 * time.Hour)
	cut7d := now.Add(-7 * 24 * time.Hour)

	for _, ln := range lines {
		// ignored: Color token is assigned via DefaultLogCategories.
		key, label, _ := monitoring.LogCategoryGroup(ln.category, isAP)
		if !ln.at.Before(cut7d) {
			hk := [2]string{fmt.Sprintf("%02d", ln.at.Hour()), key}
			baseHour[hk]++
		}
		if ln.at.Before(from) {
			continue
		}
		if idx, ok := catIdx[key]; ok {
			cats[idx].Total++
		}
		bAt := (ln.at.Unix() / bucketSec) * bucketSec
		if idx, ok := barIdx[bAt]; ok {
			bars[idx].Counts[key]++
			bars[idx].Total++
		}
		if !ln.at.Before(cut24) {
			hk := [2]string{fmt.Sprintf("%02d", ln.at.Hour()), key}
			curHour[hk]++
			if curHourSample[hk] == "" {
				curHourSample[hk] = ln.message
			}
			collectLoginAndCPE(ln, loginMap, cpeMap, isAP)
		}
		collectRecurrence(ln, key, label, recMap)
	}
	return logAggResult{
		categories:     cats,
		bars:           bars,
		peaks:          buildLogPeaks(curHour, baseHour, curHourSample, now, isAP),
		recurrences:    topRecurrences(recMap),
		loginFailures:  topLoginFailures(loginMap),
		cpeDisconnects: topCPEDisconnects(cpeMap),
	}
}

func initLogBars(from, now time.Time, bucketSec int64) []monitoring.LogBarBucket {
	start := (from.Unix() / bucketSec) * bucketSec
	end := (now.Unix() / bucketSec) * bucketSec
	out := []monitoring.LogBarBucket{}
	for t := start; t <= end; t += bucketSec {
		tm := time.Unix(t, 0).UTC()
		lbl := tm.Format("02/01")
		if bucketSec == 3600 {
			lbl = fmt.Sprintf("%02dh", tm.Hour())
		}
		out = append(out, monitoring.LogBarBucket{At: t, Label: lbl, Counts: map[string]int{}})
	}
	return out
}

type cpeDiscAgg struct {
	reason    string
	filterKey string
	count     int
	perCPE    map[string]int
}

func collectLoginAndCPE(
	ln rawLogLine,
	loginMap map[string]*monitoring.LogLoginFailureRow,
	cpeMap map[string]*cpeDiscAgg,
	isAP bool,
) {
	if user, src, via, ok := monitoring.ParseLoginFailure(ln.message); ok {
		k := src + "|" + user + "|" + via
		row := loginMap[k]
		if row == nil {
			row = &monitoring.LogLoginFailureRow{Source: src, User: user, Via: via}
			loginMap[k] = row
		}
		row.Count24h++
		row.LastAt = equipment.PPTime(ln.at)
	}
	if isAP {
		if cpe, reason, fkey, ok := monitoring.ParseCPEDisconnect(ln.message); ok {
			agg := cpeMap[reason]
			if agg == nil {
				agg = &cpeDiscAgg{reason: reason, filterKey: fkey, perCPE: map[string]int{}}
				cpeMap[reason] = agg
			}
			agg.count++
			agg.perCPE[cpe]++
		}
	}
}

func collectRecurrence(ln rawLogLine, key, label string, recMap map[string]*monitoring.LogRecurrenceRow) {
	pat := monitoring.NormalizeLogPattern(ln.message)
	k := key + "|" + pat
	row := recMap[k]
	stamp := equipment.PPTime(ln.at)
	if row == nil {
		recMap[k] = &monitoring.LogRecurrenceRow{
			Pattern: pat, Category: key, CatLabel: label, Count: 1, FirstAt: stamp, LastAt: stamp,
		}
		return
	}
	row.Count++
	row.LastAt = stamp
}

func buildLogPeaks(
	curHour, baseHour map[[2]string]int,
	samples map[[2]string]string,
	now time.Time,
	isAP bool,
) []monitoring.LogPeakRow {
	peaks := []monitoring.LogPeakRow{}
	for hk, cnt := range curHour {
		if cnt < 3 {
			continue
		}
		normal := float64(baseHour[hk]) / 7.0
		if float64(cnt) < normal*2.0 && cnt < 5 {
			continue
		}
		// ignored: Only display label is needed for peak rows.
		_, label, _ := monitoring.LogCategoryGroup(hk[1], isAP)
		var h int
		// ignored: hk[0] is always formatted as %02d.
		_, _ = fmt.Sscanf(hk[0], "%d", &h)
		from := time.Date(now.Year(), now.Month(), now.Day(), h, 0, 0, 0, time.UTC)
		if from.After(now) {
			from = from.Add(-24 * time.Hour)
		}
		peaks = append(peaks, monitoring.LogPeakRow{
			When:      fmt.Sprintf("%02d:00–%02d:00", h, (h+1)%24),
			FromUnix:  from.Unix(),
			ToUnix:    from.Add(time.Hour).Unix(),
			Category:  hk[1],
			CatLabel:  label,
			Count:     cnt,
			NormalAvg: normal,
			TopSample: samples[hk],
		})
	}
	monitoring.SortLogPeaks(peaks)
	if len(peaks) > 10 {
		peaks = peaks[:10]
	}
	return peaks
}

func topRecurrences(m map[string]*monitoring.LogRecurrenceRow) []monitoring.LogRecurrenceRow {
	out := make([]monitoring.LogRecurrenceRow, 0, len(m))
	for _, r := range m {
		if r.Count >= 2 {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	if len(out) > 15 {
		out = out[:15]
	}
	return out
}

func topLoginFailures(m map[string]*monitoring.LogLoginFailureRow) []monitoring.LogLoginFailureRow {
	out := make([]monitoring.LogLoginFailureRow, 0, len(m))
	for _, r := range m {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count24h > out[j].Count24h })
	if len(out) > 15 {
		out = out[:15]
	}
	return out
}

func topCPEDisconnects(m map[string]*cpeDiscAgg) []monitoring.LogCPEDisconnectRow {
	out := make([]monitoring.LogCPEDisconnectRow, 0, len(m))
	for _, a := range m {
		worst, worstN := "—", 0
		for cpe, n := range a.perCPE {
			if n > worstN {
				worst, worstN = cpe, n
			}
		}
		out = append(out, monitoring.LogCPEDisconnectRow{
			Reason: a.reason, Count24h: a.count, CPECount: len(a.perCPE), WorstCPE: worst, FilterKey: a.filterKey,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count24h > out[j].Count24h })
	return out
}
