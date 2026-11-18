package routerssh

import (
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"time"
)

const liveCounterCacheTTL = 2 * time.Minute

type liveCounterSnapshot struct {
	version    string
	recordedAt time.Time
	tunnels    []equipment.PPTunnel
}

func (r *Registry) recordLiveCounters(
	deviceID, version string, recordedAt time.Time, tunnels []equipment.PPTunnel,
) {
	if r == nil || deviceID == "" || version == "" || len(tunnels) == 0 {
		return
	}
	e := r.entryFor(deviceID)
	if e == nil {
		return
	}
	copied := make([]equipment.PPTunnel, len(tunnels))
	for i, t := range tunnels {
		copied[i] = clonePPTunnel(t)
	}
	e.mu.Lock()
	e.liveCounters = &liveCounterSnapshot{
		version: version, recordedAt: recordedAt, tunnels: copied,
	}
	e.mu.Unlock()
}

func (r *Registry) latestLiveCounters(
	deviceID, version string, now time.Time,
) *liveCounterSnapshot {
	if r == nil || deviceID == "" || version == "" {
		return nil
	}
	e := r.entryFor(deviceID)
	if e == nil {
		return nil
	}
	e.mu.Lock()
	snap := e.liveCounters
	e.mu.Unlock()
	if snap == nil || snap.version != version {
		return nil
	}
	age := now.Sub(snap.recordedAt)
	if age < 0 || age > liveCounterCacheTTL {
		return nil
	}
	copied := make([]equipment.PPTunnel, len(snap.tunnels))
	for i, t := range snap.tunnels {
		copied[i] = clonePPTunnel(t)
	}
	return &liveCounterSnapshot{
		version: snap.version, recordedAt: snap.recordedAt, tunnels: copied,
	}
}

func clonePPTunnel(t equipment.PPTunnel) equipment.PPTunnel {
	if t.RX != nil {
		v := *t.RX
		t.RX = &v
	}
	if t.TX != nil {
		v := *t.TX
		t.TX = &v
	}
	if t.MTU != nil {
		v := *t.MTU
		t.MTU = &v
	}
	if t.RouterCPU != nil {
		v := *t.RouterCPU
		t.RouterCPU = &v
	}
	return t
}

func buildSeededTunnelsFromPulse(
	o *equipment.PPObservation, counters []equipment.PPTunnel, sample equipment.PPInterval,
) []equipment.PPTunnel {
	if o == nil || len(counters) == 0 || !o.Provenance.RouterFinalUptime.Known {
		return nil
	}
	counts := map[string]int{}
	byIface := map[string]equipment.PPRow{}
	for _, r := range o.Rows {
		if r.State != "OFFLINE" && r.Login != "" {
			counts[r.Login]++
			byIface["<pppoe-"+r.Login+">"] = r
		}
	}
	out := make([]equipment.PPTunnel, 0, len(counters))
	for _, t := range counters {
		r, ok := byIface[t.Name]
		if !ok || counts[r.Login] != 1 || t.RX == nil || t.TX == nil {
			continue
		}
		out = append(out, equipment.PPTunnel{
			ID: r.RemoteID, Name: t.Name, Login: r.Login, Caller: r.Caller,
			Address: r.Address, Uptime: r.Uptime,
			RouterUptime: o.Provenance.RouterFinalUptime,
			RX:           t.RX, TX: t.TX, Sample: sample,
		})
	}
	return out
}

func (s *ppBandSampler) cachedCounterSnapshot() *liveCounterSnapshot {
	if s.registry == nil || s.scope != ppScopeLive {
		return nil
	}
	return s.registry.latestLiveCounters(s.deviceID, s.expectedVersion, s.origin)
}

func (s *ppBandSampler) publishFromCached(
	cached *liveCounterSnapshot, first []equipment.PPTunnel,
	accumulators []pppoe.PPTrafficAccumulator,
	publish func(*equipment.PPReadResult) equipment.Code,
) (*equipment.PPReadResult, bool, equipment.Code) {
	matched, rebased, ok := matchCachedTunnels(cached, first, s.origin)
	if !ok {
		return nil, false, equipment.OK
	}
	res, c := s.buildMeasuredSampleResult(matched, rebased, accumulators)
	if c != equipment.OK || !hasAnyRateRow(res.Rows) {
		return nil, false, equipment.OK
	}
	if c := publish(res); c != equipment.OK {
		return nil, false, c
	}
	return res, true, equipment.OK
}

func matchCachedTunnels(
	cached *liveCounterSnapshot, current []equipment.PPTunnel, origin time.Time,
) ([]equipment.PPTunnel, []equipment.PPTunnel, bool) {
	offset := origin.Sub(cached.recordedAt).Nanoseconds()
	if offset < 0 {
		return nil, nil, false
	}
	type tunnelKey struct{ id, name, login, caller, addr string }
	byKey := make(map[tunnelKey]equipment.PPTunnel, len(cached.tunnels))
	for _, t := range cached.tunnels {
		if t.ID != "" {
			byKey[tunnelKey{t.ID, t.Name, t.Login, t.Caller, t.Address}] = t
		}
	}
	matched := make([]equipment.PPTunnel, len(current))
	rebased := make([]equipment.PPTunnel, len(current))
	any := false
	for i, cur := range current {
		rebased[i] = cur
		if cur.Sample.Known {
			rebased[i].Sample = equipment.PPInterval{
				Known: true, Min: cur.Sample.Min + offset, Max: cur.Sample.Max + offset,
			}
		}
		prev, ok := byKey[tunnelKey{cur.ID, cur.Name, cur.Login, cur.Caller, cur.Address}]
		if !ok || !prev.Sample.Known {
			continue
		}
		matched[i] = prev
		any = true
	}
	return matched, rebased, any
}

func hasAnyRateRow(rows []equipment.PPReadRow) bool {
	for _, r := range rows {
		if r.Download != nil || r.Upload != nil {
			return true
		}
	}
	return false
}
