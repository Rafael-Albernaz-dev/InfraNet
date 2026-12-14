package storage

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
	"infradesktop/internal/modules/pulse"
)

func TestMonitoringDefaultsToTrafficInTheRequestedWindow(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Minute).Add(-3 * time.Minute)
	counters := func(name, kind string, bytes uint64) pulse.InterfaceCounter {
		return pulse.InterfaceCounter{Name: name, Kind: kind, RxBytes: &bytes, TxBytes: &bytes}
	}
	code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		for i := range 2 {
			at := start.Add(time.Duration(i) * time.Minute)
			reading := pulse.Reading{At: at, Interfaces: []pulse.InterfaceCounter{
				counters("wlan-a", "wlan", 115_000_000_000_000+uint64(i)*22_500),
				counters("wlan-b", "wlan", 1+uint64(i)*450_000_000),
			}}
			if err := persistReadingMonitoringSeries(ctx, tx, target.Device, reading); err != nil {
				t.Fatal(err)
			}
		}
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatalf("persist: %s", code)
	}
	for _, kind := range []string{monitoring.KindTraffic, monitoring.KindAPTraffic, monitoring.KindInterface} {
		series, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
			DeviceID: target.Device.ID, Kind: kind, Window: monitoring.Window24h,
			FromUnix: start.Unix(), ToUnix: start.Add(2 * time.Minute).Unix(),
		})
		if code != equipment.OK || series.Interface != "wlan-b" || series.Stats.Now == nil || *series.Stats.Now != 60 {
			t.Fatalf("%s: code=%s interface=%s now=%v", kind, code, series.Interface, series.Stats.Now)
		}
	}
}

func TestMonitoringCapacityUsesWirelessTrafficAndRequiresModulation(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Minute).Add(-4 * time.Minute)
	for i := range 3 {
		at := start.Add(time.Duration(i) * time.Minute)
		radio := &pulse.APRadioReading{Clients: 1}
		if i == 1 {
			capacity := int64(105_000)
			radio.CapKbps = &capacity
		}
		wireless, wired := uint64(i)*150_000_000, uint64(i)*600_000_000
		reading := pulse.Reading{At: at, APRadio: radio, Interfaces: []pulse.InterfaceCounter{
			{Name: "setor", Kind: "wlan", RxBytes: &wireless, TxBytes: &wireless},
			{Name: "ether1", Kind: "ether", RxBytes: &wired, TxBytes: &wired},
		}}
		if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
			if err := persistReadingMonitoringSeries(ctx, tx, target.Device, reading); err != nil {
				t.Fatal(err)
			}
			return equipment.OK
		}); code != equipment.OK {
			t.Fatalf("persist: %s", code)
		}
	}
	input := monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindAPCapacity, Window: monitoring.Window24h,
		FromUnix: start.Unix(), ToUnix: start.Add(time.Minute).Unix(),
	}
	series, code := j.st.MonitoringSeries(ctx, companyX, input)
	if code != equipment.OK || !series.Supported || series.Stats.Now == nil ||
		*series.Stats.Now != 40 || series.Stats.Now2 == nil || *series.Stats.Now2 != 105 {
		t.Fatalf("wireless throughput/capacity missing: code=%s stats=%+v", code, series.Stats)
	}
	input.FromUnix = start.Add(2 * time.Minute).Unix()
	input.ToUnix = start.Add(3 * time.Minute).Unix()
	series, code = j.st.MonitoringSeries(ctx, companyX, input)
	if code != equipment.OK || series.Supported || len(series.Points) != 0 {
		t.Fatalf("window without modulation: code=%s supported=%t points=%d", code, series.Supported, len(series.Points))
	}
}

func TestMonitoringAPTrafficDefaultsToWirelessInterface(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	at := time.Now().UTC().Truncate(time.Minute).Add(-time.Minute)
	if code := j.st.ppWrite(ctx, companyX, func(tx *sql.Tx) equipment.Code {
		for _, row := range []struct {
			sample monitoring.InterfaceSample
			kbps   int64
		}{
			{monitoring.InterfaceSample{Name: "sector", Kind: "wlan"}, 20_000},
			{monitoring.InterfaceSample{Name: "ether-uplink", Kind: "ether"}, 60_000},
		} {
			id, err := insertMonitoringInterface(ctx, tx, target.Device.ID, row.sample, at.Unix(), 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := upsertInterfaceBucket(ctx, tx, id, at.Unix(), ifaceDeltaResult{rxKbps: row.kbps}); err != nil {
				t.Fatal(err)
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatalf("persist interfaces: %s", code)
	}
	series, code := j.st.MonitoringSeries(ctx, companyX, monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindAPTraffic, Window: monitoring.Window24h,
	})
	if code != equipment.OK || series.Interface != "sector" {
		t.Fatalf("default radio interface: code=%s interface=%s", code, series.Interface)
	}
}

func TestMonitoringLatencyPreservesLossAndIgnoresUntimedReplies(t *testing.T) {
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	start := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	input := monitoring.SeriesInput{
		DeviceID: target.Device.ID, Kind: monitoring.KindLatency, Window: monitoring.Window24h,
		FromUnix: start.Unix(), ToUnix: start.Add(2 * time.Minute).Unix(),
	}
	observations := []struct {
		offset  int
		rtt     time.Duration
		outcome pulse.Outcome
	}{
		{0, 0, pulse.Reply}, {60, 12 * time.Millisecond, pulse.Reply},
		{70, 12 * time.Millisecond, pulse.Reply}, {80, 12 * time.Millisecond, pulse.Reply}, {90, 0, pulse.NoReply},
	}
	for _, observation := range observations {
		at := start.Add(time.Duration(observation.offset) * time.Second)
		status := pulse.DeviceStatus{CheckedAt: at, State: pulse.Online,
			ProbeSample: pulse.Sample{At: at, RTT: observation.rtt, Outcome: observation.outcome}}
		snap := pulse.Snapshot{Devices: map[string]pulse.DeviceStatus{target.Device.ID: status}}
		for range 2 {
			if err := j.st.SavePresence(ctx, companyX, snap, at); err != nil {
				t.Fatal(err)
			}
		}
	}
	series, code := j.st.MonitoringSeries(ctx, companyX, input)
	if code != equipment.OK || len(series.Points) != 2 || series.Points[0].Avg != nil {
		t.Fatalf("series code=%s points=%+v", code, series.Points)
	}
	assertLatencyPoint(t, series.Points[1])
	loss := (monitoringQuery{j.st.unit}).queryLossPct(ctx, target.Device.ID, start.Add(time.Minute).Unix())
	if loss == nil || *loss != 25 {
		t.Fatalf("three replies and one timeout: loss=%v", loss)
	}
	runTestSeriesGC(t, j, start.Add(49*time.Hour))
	input.Window = monitoring.Window7d
	series, code = j.st.MonitoringSeries(ctx, companyX, input)
	if code != equipment.OK || len(series.Points) != 1 {
		t.Fatalf("compacted series code=%s points=%+v", code, series.Points)
	}
	assertLatencyPoint(t, series.Points[0])
}

func assertLatencyPoint(t *testing.T, point monitoring.BucketPoint) {
	t.Helper()
	if point.Avg == nil || *point.Avg != 12 || point.Samples != 3 {
		t.Fatalf("expected 3 measurements averaging 12 ms: %+v", point)
	}
}
