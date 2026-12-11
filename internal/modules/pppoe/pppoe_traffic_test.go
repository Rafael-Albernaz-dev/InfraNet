package pppoe

import (
	"infradesktop/internal/modules/inventory"
	"math"
	"testing"
	"time"
)

func trafficPair() (PPTunnel, PPTunnel) {
	ptr := func(n uint64) *uint64 { return &n }
	a := PPTunnel{
		ID: "a", Name: "tunnel", Login: "synthetic", Caller: "caller", Address: "198.51.100.1",
		RX: ptr(100), TX: ptr(200),
		Sample: PPInterval{
			Known: true, Min: int64(time.Second), Max: int64(1100 * time.Millisecond),
		},
		Uptime: PPInterval{
			Known: true, Min: int64(time.Hour), Max: int64(time.Hour + time.Second),
		},
		RouterUptime: PPInterval{
			Known: true, Min: int64(24 * time.Hour), Max: int64(24*time.Hour + time.Second),
		},
	}
	b := a
	b.RX = ptr(1100)
	b.TX = ptr(2200)
	b.Sample = PPInterval{
		Known: true, Min: int64(3100 * time.Millisecond), Max: int64(3300 * time.Millisecond),
	}
	b.Uptime.Min += int64(2 * time.Second)
	b.Uptime.Max += int64(2 * time.Second)
	b.RouterUptime.Min += int64(2 * time.Second)
	b.RouterUptime.Max += int64(2 * time.Second)
	return a, b
}

func TestPPPoETrafficSummaryExactDirectionGapsAndImmutablePublication(t *testing.T) {
	a, b := trafficPair()
	acc := PPTrafficAccumulator{}
	first := acc.Add(a, b)
	if first.DownloadBytes != "2000" || first.UploadBytes != "1000" ||
		first.AverageDownload == nil || first.AverageDownload.Min > 16000.0/2.3 ||
		first.AverageDownload.Max < 8000 || first.Gaps != 0 {
		t.Fatal("wrong byte totals or coverage", first)
	}
	peak := *first.PeakDownload
	point := first.Points[0]
	reset := b
	n := uint64(1)
	reset.TX = &n
	reset.Sample = PPInterval{
		Known: true, Min: int64(4 * time.Second), Max: int64(4100 * time.Millisecond),
	}
	second := acc.Add(b, reset)
	if second.Gaps != 1 || second.DownloadBytes != "2000" ||
		!second.Points[0].Gap || second.PeakDownload.Min != peak.Min {
		t.Fatal("reset became zero or lost sampled peak", second)
	}
	if first.Gaps != 0 || first.Points[0].Gap ||
		first.Points[0].T != point.T || first.PeakDownload.Min != peak.Min {
		t.Fatal("later sample mutated published snapshot")
	}
	assertTrafficUncertaintiesAndZero(t, a, b)
}

func assertTrafficUncertaintiesAndZero(t *testing.T, a, b PPTunnel) {
	t.Helper()
	for _, change := range []string{"reconnect", "missing", "overlap"} {
		x, y := trafficPair()
		switch change {
		case "reconnect":
			y.ID = "new"
		case "missing":
			y.RX = nil
		case "overlap":
			y.Sample = x.Sample
		}
		fresh := PPTrafficAccumulator{}
		r := fresh.Add(x, y)
		if r.Gaps != 1 || r.AverageDownload != nil || r.CoveredNS != 0 {
			t.Fatal("uncertainty became observed zero", change, r)
		}
	}
	zero := a
	zero.Sample = b.Sample
	zero.Uptime = b.Uptime
	zero.RouterUptime = b.RouterUptime
	fresh := PPTrafficAccumulator{}
	r := fresh.Add(a, zero)
	if r.AverageDownload == nil || r.AverageDownload.Max != 0 || r.Gaps != 0 {
		t.Fatal("valid zero lost", r)
	}
	full := PPTrafficAccumulator{down: math.MaxUint64}
	r = full.Add(a, b)
	if !r.Overflow || r.AverageDownload != nil || r.Gaps != 1 {
		t.Fatal("overflow silently wrapped", r)
	}
}

func TestPPPoETrafficLoadAbortAtExactContractBoundaries(t *testing.T) {
	cpu := uint64(60)
	v := TrafficLoadSafety{
		HealthDuration: 10 * time.Second, CPU: &cpu, PingSent: 3, PingReceived: 3,
	}
	if TrafficLoadAbort(v) {
		t.Fatal("valid boundary rejected")
	}
	for _, why := range []string{"health", "timeout", "cpu", "loss", "unknown"} {
		x := v
		switch why {
		case "health":
			x.HealthDuration++
		case "timeout":
			x.TimedOut = true
		case "cpu":
			n := uint64(61)
			x.CPU = &n
		case "loss":
			x.PingReceived = 2
		case "unknown":
			x.CPU = nil
		}
		if !TrafficLoadAbort(x) {
			t.Fatal("unsafe load was admitted", why)
		}
	}
}

func TestPPPoETrafficRetentionDoesNotExpandOtherScopes(t *testing.T) {
	now := time.Now()
	s := inventory.Service{
		Now:  func() time.Time { return now },
		Jobs: map[string]*RunningJob{},
	}
	for _, scope := range []string{"traffic", "live", "secret"} {
		s.Jobs[scope] = &RunningJob{
			Released: true,
			Finished: now.Add(-3 * time.Minute),
			PPInput:  PPInput{Scope: scope},
		}
	}
	s.PruneLocked()
	if len(s.Jobs) != 1 || s.Jobs["traffic"] == nil {
		t.Fatal("retention was expanded globally", s.Jobs)
	}
	now = now.Add(2 * time.Minute)
	s.PruneLocked()
	if len(s.Jobs) != 0 {
		t.Fatal("traffic cache unbounded")
	}
}

func TestAbandonedLiveReadsLeaveTheJobLimitEarly(t *testing.T) {
	now := time.Now()
	s := inventory.Service{Now: func() time.Time { return now }, Jobs: map[string]*RunningJob{}}
	add := func(name, scope, state string, retained bool) {
		j := &RunningJob{Released: true, Finished: now, PPInput: PPInput{Scope: scope}, RetainTraffic: retained}
		j.Command.Op = "pppoe.read-start"
		j.View.State = state
		s.Jobs[name] = j
	}
	add("live", "live", "CANCELLED", false)
	add("traffic", "traffic", "CANCELLED", false)
	add("stopped traffic", "traffic", "CANCELLED", true)
	add("finished live", "live", "SUCCEEDED", false)
	add("cancelled secret", "secret", "CANCELLED", false)
	s.PruneLocked()
	if len(s.Jobs) != 5 {
		t.Fatal("a cancelled read vanished before its caller could confirm it")
	}
	now = now.Add(6 * time.Second)
	s.PruneLocked()
	if len(s.Jobs) != 3 || s.Jobs["live"] != nil || s.Jobs["traffic"] != nil {
		t.Fatalf("%d jobs left; abandoned live reads must leave and the others stay", len(s.Jobs))
	}
}
