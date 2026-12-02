package routerssh

import (
	"context"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"log"
	"time"
)

func (a Adapter) ReadPP(
	ctx context.Context, req equipment.PPReadRequest,
) (returned *equipment.PPReadResult, code equipment.Code) {
	d, user, secret, scope := req.Device, req.User, req.Secret, req.Scope
	target, publish, check := req.Target, req.Publish, req.Check
	req.Secret = ""
	defer func() {
		returned = normalizePPReadFailure(returned, code)
	}()
	if scope == equipment.PingWindowScope {
		req.User, req.Secret = user, secret
		return a.readPingWindow(ctx, req)
	}
	if handled, res, c := a.dispatchDirectReadScope(ctx, ppReadOptions{d, user, secret, scope, target}, check); handled {
		return res, c
	}
	if !isBandSampledScope(scope) || target == nil {
		return nil, equipment.Invalid
	}
	return a.runBandSampledRead(ctx, ppReadOptions{d, user, secret, scope, target}, publish, check)
}

func normalizePPReadFailure(
	returned *equipment.PPReadResult, code equipment.Code,
) *equipment.PPReadResult {
	if code != equipment.Partial && code != equipment.CollectorDefect {
		return returned
	}
	reason := "READ:inconsistent"
	if code == equipment.CollectorDefect {
		reason = "READ:syntax"
	}
	if returned != nil && equipment.ValidCollectorReason(code, returned.FailureReason) {
		reason = returned.FailureReason
	}
	log.Printf("routerssh collector failure: code=%s reason=%s", code, reason)
	return &equipment.PPReadResult{FailureReason: reason}
}

func (a Adapter) dispatchDirectReadScope(
	ctx context.Context, options ppReadOptions, check func() equipment.Code,
) (bool, *equipment.PPReadResult, equipment.Code) {
	d, user, secret, scope, target := options.device, options.user, options.secret, options.scope, options.target
	if equipment.IsConcentratorRead(scope) {
		res, code := a.readConcentrator(ctx, options, check)
		return true, res, code
	}
	options.secret = ""
	switch scope {
	case equipment.PPPCatalogScope:
		res, c := a.readPPPCatalog(ctx, d, user, secret, check)
		secret = ""
		return true, res, c
	case "operations":
		res, c := a.readDeviceOperational(ctx, d, user, secret, check)
		return true, res, c
	case "health":
		res, c := a.readPPHealth(ctx, d, user, secret, check)
		return true, res, c
	case "log":
		res, c := a.readPPLog(ctx, d, user, secret, target, check)
		return true, res, c
	case "secret":
		res, c := a.readPPSecret(ctx, d, user, secret, target, check)
		return true, res, c
	default:
		return false, nil, equipment.OK
	}
}

const ppScopeLive = string(equipment.RadioLive)

func isBandSampledScope(scope string) bool {
	return scope == "bandwidth" || scope == ppScopeLive || scope == "traffic" || scope == "top"
}

type ppBandSampler struct {
	conn            *ppConnection
	deviceID        string
	command         string
	scope           string
	origin          time.Time
	sampleStarted   time.Time
	started         string
	expectedVersion string
	target          *equipment.PPReadTarget
	now             func() time.Time
	wait            func(context.Context, time.Duration) equipment.Code
	sampleFn        func() ([]equipment.PPTunnel, equipment.Code)
	registry        *Registry
}

// recordFirstSample logs the first published rate and keeps it for
// infranet-inspect conns. Registry methods are nil-safe.
func (s *ppBandSampler) recordFirstSample(source string) {
	elapsed := s.elapsedMS()
	log.Printf("routerssh meter event=first_sample device=%s scope=%s source=%s elapsed_ms=%d",
		s.deviceID, s.scope, source, elapsed)
	s.registry.RecordFirstSample(s.deviceID, s.scope, source, elapsed, s.currentTime())
}

func (s *ppBandSampler) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *ppBandSampler) elapsedNS() int64 {
	return s.currentTime().Sub(s.origin).Nanoseconds()
}

func (s *ppBandSampler) elapsedMS() int64 {
	return s.currentTime().Sub(s.origin).Milliseconds()
}

func (s *ppBandSampler) logStage(stage string) {
	log.Printf("routerssh meter event=stage device=%s scope=%s stage=%s elapsed_ms=%d",
		s.deviceID, s.scope, stage, s.elapsedMS())
}

func (s *ppBandSampler) readSample() ([]equipment.PPTunnel, equipment.Code) {
	s.sampleStarted = s.currentTime()
	if s.sampleFn != nil {
		return s.sampleFn()
	}
	return s.sample()
}

func (s *ppBandSampler) waitStep(ctx context.Context, d time.Duration) equipment.Code {
	if s.wait != nil {
		return s.wait(ctx, d)
	}
	return waitSampleInterval(ctx, d)
}

type ppReadOptions struct {
	device              equipment.Device
	user, secret, scope string
	target              *equipment.PPReadTarget
}

func (a Adapter) runBandSampledRead(
	ctx context.Context, options ppReadOptions,
	publish func(*equipment.PPReadResult) equipment.Code,
	check func() equipment.Code,
) (*equipment.PPReadResult, equipment.Code) {
	d, user, secret, scope, target := options.device, options.user, options.secret, options.scope, options.target
	options.secret = ""
	origin := time.Now()
	deviceID := registryDeviceKey(d)
	connection, c := a.openPPConnection(ctx, d, user, secret, check, pppoe.PPReadBudget(scope))
	secret = ""
	if c != equipment.OK {
		return nil, c
	}
	defer connection.close()
	log.Printf("routerssh meter event=stage device=%s scope=%s stage=open_conn elapsed_ms=%d",
		deviceID, scope, time.Since(origin).Milliseconds())
	commandRows := target.Rows
	if scope == ppScopeLive {
		commandRows = nil
	}
	command, ok := pppoeparse.BuildPPFastBandCommand(commandRows)
	if !ok {
		return nil, equipment.Invalid
	}
	sampler := &ppBandSampler{
		conn:            connection,
		deviceID:        deviceID,
		command:         command,
		scope:           scope,
		origin:          origin,
		started:         equipment.PPTime(origin),
		expectedVersion: target.Observation.Provenance.Version,
		target:          target,
		registry:        a.Registry,
	}
	return sampler.loop(ctx, publish)
}

func (s *ppBandSampler) sample() ([]equipment.PPTunnel, equipment.Code) {
	begin := s.elapsedNS()
	ageStart := s.currentTime().Sub(s.target.Prepared).Nanoseconds()
	text, c := s.conn.run(s.command)
	if c != equipment.OK {
		return nil, c
	}
	rows, version, c := pppoeparse.ParsePPBand(text)
	if c != equipment.OK {
		return nil, c
	}
	if s.expectedVersion == "" && s.scope == "top" {
		s.expectedVersion = version
	}
	if version != s.expectedVersion {
		return nil, equipment.ObservationIncompatible
	}
	window := equipment.PPInterval{Known: true, Min: begin, Max: s.elapsedNS()}
	age := equipment.PPInterval{
		Known: true,
		Min:   s.target.Age.Min + ageStart,
		Max:   s.target.Age.Max + s.currentTime().Sub(s.target.Prepared).Nanoseconds(),
	}
	for i := range rows {
		rows[i].Sample = window
	}
	if s.registry != nil && len(rows) > 0 {
		s.registry.recordLiveCounters(s.deviceID, version, s.origin, rows)
	}
	if s.scope == "top" {
		return rows, equipment.OK
	}
	selected := pppoe.MatchPPRead(s.target, rows, age)
	for i := range selected {
		if selected[i].ID == "" {
			selected[i].Sample = window
		}
	}
	return selected, equipment.OK
}

func (s *ppBandSampler) loop(
	ctx context.Context, publish func(*equipment.PPReadResult) equipment.Code,
) (*equipment.PPReadResult, equipment.Code) {
	accumulators := make([]pppoe.PPTrafficAccumulator, len(s.target.Rows))
	first, result, publishedFirst, refinedLogged, c := s.prepareInitialSample(accumulators, publish)
	if c != equipment.OK {
		return nil, c
	}
	stagesLogged := false
	for {
		wait := s.nextSampleWait()
		if done, res, code := s.checkStreamDeadline(ctx, wait, result); done {
			return res, code
		}
		if c := s.waitStep(ctx, wait); c != equipment.OK {
			return nil, c
		}
		if !stagesLogged {
			s.logStage("wait")
		}
		second, c := s.readSample()
		if !stagesLogged {
			s.logStage("sample_2")
			stagesLogged = true
		}
		if c != equipment.OK {
			return nil, s.handleSampleFailure(c, first, result, accumulators, publish)
		}
		result, c = s.buildMeasuredSampleResult(first, second, accumulators)
		if c != equipment.OK {
			return nil, c
		}
		publishedFirst, refinedLogged = s.logSampleProgress(publishedFirst, refinedLogged)
		if s.scope != ppScopeLive && s.scope != "traffic" {
			return result, equipment.OK
		}
		if c := publish(result); c != equipment.OK {
			return nil, c
		}
		first = second
	}
}

func (s *ppBandSampler) prepareInitialSample(
	accumulators []pppoe.PPTrafficAccumulator, publish func(*equipment.PPReadResult) equipment.Code,
) ([]equipment.PPTunnel, *equipment.PPReadResult, bool, bool, equipment.Code) {
	var result *equipment.PPReadResult
	publishedFirst, refinedLogged := false, false
	if s.scope == ppScopeLive {
		if seed, ok := s.buildSeedResult(); ok {
			s.logStage("seed")
			s.recordFirstSample("seed")
			if c := publish(seed); c != equipment.OK {
				return nil, nil, false, false, c
			}
			result, publishedFirst = seed, true
		}
	}
	cached := s.cachedCounterSnapshot()
	first, c := s.readSample()
	if c != equipment.OK {
		return nil, nil, false, false, c
	}
	s.logStage("sample_1")
	if s.scope == ppScopeLive && cached != nil {
		initial, ok, pubCode := s.publishFromCached(cached, first, accumulators, publish)
		if pubCode != equipment.OK {
			return nil, nil, false, false, pubCode
		}
		if ok {
			result = initial
			publishedFirst, refinedLogged = s.logSampleProgress(publishedFirst, refinedLogged)
		}
	}
	return first, result, publishedFirst, refinedLogged, equipment.OK
}

func (s *ppBandSampler) nextSampleWait() time.Duration {
	if s.scope != ppScopeLive && s.scope != "traffic" {
		return time.Second
	}
	// Space SSH starts without adding the read and publish time to the interval.
	return max(0, 2*time.Second-s.currentTime().Sub(s.sampleStarted))
}

func (s *ppBandSampler) logSampleProgress(publishedFirst, refinedLogged bool) (bool, bool) {
	if !publishedFirst {
		s.recordFirstSample("measured")
		return true, true
	}
	if !refinedLogged {
		log.Printf("routerssh meter event=refined_sample device=%s scope=%s elapsed_ms=%d",
			s.deviceID, s.scope, s.elapsedMS())
		return true, true
	}
	return publishedFirst, refinedLogged
}

func (s *ppBandSampler) buildSeedResult() (*equipment.PPReadResult, bool) {
	hasRate := false
	rows := make([]equipment.PPReadRow, 0, len(s.target.Rows))
	for _, row := range s.target.Rows {
		if row.Download != nil || row.Upload != nil {
			hasRate = true
		}
		rows = append(rows, equipment.PPReadRow{
			Kind: "session", RowID: row.ID, Login: row.Login,
			Download: row.Download, Upload: row.Upload, Uptime: row.Uptime,
		})
	}
	if !hasRate {
		return nil, false
	}
	res := &equipment.PPReadResult{
		Version: s.expectedVersion, Scope: s.scope,
		Started: s.started, Ended: equipment.PPTime(s.currentTime()),
		Duration: s.elapsedNS(), Rows: rows,
	}
	measured, c := ppMeasureRead(res)
	if c != equipment.OK {
		return nil, false
	}
	return measured, true
}

func (s *ppBandSampler) checkStreamDeadline(
	ctx context.Context, interval time.Duration, result *equipment.PPReadResult,
) (bool, *equipment.PPReadResult, equipment.Code) {
	if s.scope != ppScopeLive && s.scope != "traffic" {
		return false, nil, equipment.OK
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return true, nil, equipment.Invalid
	}
	if deadline.Sub(s.currentTime()) <= interval+time.Second {
		if result == nil {
			return true, nil, equipment.Partial
		}
		return true, result, equipment.OK
	}
	return false, nil, equipment.OK
}

func waitSampleInterval(ctx context.Context, interval time.Duration) equipment.Code {
	timer := time.NewTimer(interval)
	select {
	case <-ctx.Done():
		timer.Stop()
		return equipment.Cancelled
	case <-timer.C:
		return equipment.OK
	}
}

func (s *ppBandSampler) handleSampleFailure(
	c equipment.Code, first []equipment.PPTunnel, result *equipment.PPReadResult,
	accumulators []pppoe.PPTrafficAccumulator,
	publish func(*equipment.PPReadResult) equipment.Code,
) equipment.Code {
	if s.scope != "traffic" || result == nil {
		return c
	}
	snapshot := *result
	snapshot.Rows = append([]equipment.PPReadRow{}, result.Rows...)
	for i := range snapshot.Rows {
		gap := equipment.PPTunnel{
			Sample: equipment.PPInterval{Known: true, Max: s.elapsedNS()},
		}
		snapshot.Rows[i].Download = nil
		snapshot.Rows[i].Upload = nil
		snapshot.Rows[i].Traffic = accumulators[i].Add(first[i], gap)
	}
	snapshot.Ended = equipment.PPTime(s.currentTime())
	snapshot.Duration = s.elapsedNS()
	measured, code := ppMeasureRead(&snapshot)
	if code == equipment.OK {
		if code = publish(measured); code != equipment.OK {
			return code
		}
	}
	return c
}

func (s *ppBandSampler) buildMeasuredSampleResult(
	first, second []equipment.PPTunnel, accumulators []pppoe.PPTrafficAccumulator,
) (*equipment.PPReadResult, equipment.Code) {
	var commands, bytes int
	if s.conn != nil && s.conn.metrics != nil {
		commands, bytes = s.conn.metrics()
	}
	result := &equipment.PPReadResult{
		Version:  s.expectedVersion,
		Scope:    s.scope,
		Started:  s.started,
		Ended:    equipment.PPTime(s.currentTime()),
		Duration: s.elapsedNS(),
		Cost: equipment.PPReadCost{
			Commands: commands, Bytes: bytes, FirstCount: len(first), LastCount: len(second),
		},
	}
	if len(first) > 0 {
		result.Cost.CPUStart = first[0].RouterCPU
	}
	if len(second) > 0 {
		result.Cost.CPUEnd = second[0].RouterCPU
	}
	if s.scope == "top" {
		populateTopConsumptionRows(result, first, second)
	} else {
		s.populateSessionReadRows(result, first, second, accumulators)
	}
	return ppMeasureRead(result)
}

func populateTopConsumptionRows(
	result *equipment.PPReadResult, first, second []equipment.PPTunnel,
) {
	previous := map[string]equipment.PPTunnel{}
	for _, row := range first {
		previous[row.ID] = row
	}
	for _, row := range second {
		download, upload := pppoe.PPBandwidth(previous[row.ID], row)
		result.Rows = append(result.Rows, equipment.PPReadRow{
			Kind: "session", Name: row.Name, Login: row.Login,
			Download: download, Upload: upload, Uptime: row.Uptime,
		})
	}
	pppoe.SortPPConsumption(result.Rows)
}

func (s *ppBandSampler) populateSessionReadRows(
	result *equipment.PPReadResult, first, second []equipment.PPTunnel,
	accumulators []pppoe.PPTrafficAccumulator,
) {
	for i, row := range s.target.Rows {
		download, upload := pppoe.PPBandwidth(first[i], second[i])
		readRow := equipment.PPReadRow{
			Kind: "session", RowID: row.ID, Login: row.Login,
			Download: download, Upload: upload, Uptime: second[i].Uptime,
		}
		if s.scope == "traffic" {
			readRow.Traffic = accumulators[i].Add(first[i], second[i])
		}
		result.Rows = append(result.Rows, readRow)
	}
}
