package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func TestCoverageExcludesRemovedDevicesAndUsesConfiguredCadence(t *testing.T) {
	j, target := ppStoreSetup(t)
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	start := end.Add(-24 * time.Hour).Unix()
	id := target.Device.ID
	const samples = "INSERT INTO collector_samples VALUES ('ping',?,?,1),('ping','removed',?,0),('metric',?,?,1)"
	if _, err := j.st.unit.Exec(samples, id, start, start, id, start); err != nil {
		t.Fatal(err)
	}
	policy := equipment.PulsePolicy{PingSeconds: 30, ReadSeconds: 120}
	if code := j.st.SetPulsePolicy(context.Background(), companyX, equipment.PulsePolicyTarget{DeviceID: id}, policy); code != equipment.OK {
		t.Fatal(code)
	}
	h, code := j.st.ReadCollectorHealth(context.Background(), companyX, end)
	if code != equipment.OK || h.Ping24h.Expected != 2880 || h.Ping24h.Found != 1 || h.Metric24h.Expected != 720 {
		t.Fatalf("unexpected coverage %s ping=%+v metric=%+v", code, h.Ping24h, h.Metric24h)
	}
}

func TestUnavailablePingIsNotARecordedLoss(t *testing.T) {
	value := pulse.DeviceStatus{CheckedAt: time.Unix(100, 0), ProbeSample: pulse.Sample{Outcome: pulse.ProbeUnavailable}}
	if _, _, valid := collectorPingBucket(value); valid {
		t.Fatal("unavailable probe counted as loss")
	}
}

func TestGapReasonsUseHistoricalMinutesAndCountEachMissingReadOnce(t *testing.T) {
	j, target := ppStoreSetup(t)
	end := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	start := end.Add(-24 * time.Hour)
	id := target.Device.ID
	for _, ev := range []struct {
		kind string
		at   int
	}{{"OFFLINE", 10}, {"READ_FAILING", 10}, {"READ_FAILING", 20}, {"READ_FAILING", 30}} {
		at := start.Add(time.Duration(ev.at) * time.Minute)
		if _, err := j.st.unit.Exec("INSERT INTO device_pulse_events(device_id,kind,started_at,ended_at) VALUES(?,?,?,?)",
			id, ev.kind, equipment.PPTime(at), equipment.PPTime(at.Add(time.Minute))); err != nil {
			t.Fatal(err)
		}
	}
	const insertSamples = `WITH RECURSIVE minute(m) AS (SELECT 0 UNION ALL SELECT m+1 FROM minute WHERE m<1439)
 INSERT INTO collector_samples
 SELECT 'metric',?,?+m*60,m<>30 FROM minute WHERE m NOT IN (10,20,40)
 UNION ALL SELECT 'ping',?,?+m*60,1 FROM minute WHERE m<>40`
	if _, err := j.st.unit.Exec(insertSamples, id, start.Unix(), id, start.Unix()); err != nil {
		t.Fatal(err)
	}
	h, code := j.st.ReadCollectorHealth(context.Background(), companyX, end)
	if code != equipment.OK || h.Metric24h.Gaps != 3 || h.GapReasons != (pulse.GapReasons{Offline: 1, ReadFailing: 1, NoSamples: 1}) {
		t.Fatalf("wrong evidence %s coverage=%+v reasons=%+v", code, h.Metric24h, h.GapReasons)
	}
}
