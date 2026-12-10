package atlassync

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestSessionSignalSerializesMissingCPEAsNull(t *testing.T) {
	now, data := radioSignalSource([]equipment.RadioMetric{{Name: "signal", Value: -65}})
	sig := buildSessionsSignal(t, now, data)
	body, err := json.Marshal(sig)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || string(fields["dbm"]) != "-65" || string(fields["cpe_dbm"]) != "null" {
		t.Fatalf("missing TX must keep measured RX and use JSON null: %s, %v", body, err)
	}
}

func TestSnapshotAndLiveReadUseBothSidesOfSameRegistration(t *testing.T) {
	now, data := radioSignalSource([]equipment.RadioMetric{{Name: "signal", Value: -65}, {Name: "remote_signal", Value: -57}})
	saved := buildSessionsSignal(t, now, data)
	batch := data.ConcentratorSessions[0]
	live := BuildLiveReadSession(batch.ConcentratorID, batch.Rows[0], now, data.RadioLinks, data.APReadings).Signal
	if !reflect.DeepEqual(saved, live) || saved.DBM == nil || *saved.DBM != -65 ||
		saved.CPEDBM == nil || *saved.CPEDBM != -57 || saved.ObservedAt == nil || *saved.ObservedAt != "2026-12-10T14:00:00Z" {
		t.Fatalf("both paths must use the same Registration, got %+v and %+v", saved, live)
	}
}

func radioSignalSource(metrics []equipment.RadioMetric) (time.Time, SourceData) {
	at := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC)
	const mac = "02:00:5E:00:00:01"
	return at, SourceData{
		ConcentratorSessions: []ConcentratorSessionBatch{{ConcentratorID: "ccr", ObservedAt: equipment.PPTime(at),
			Rows: []equipment.PPRow{{Login: "fixture"}}}},
		RadioLinks: []equipment.RadioLink{{Concentrator: "ccr", Login: "fixture", AP: "ap", MAC: mac}},
		APReadings: []equipment.RadioReading{{DeviceID: "ap", Perspective: "AP", RegistrationAt: equipment.PPTime(at),
			Clients: []equipment.RadioClient{{MAC: mac, Metrics: metrics}}}},
	}
}

func buildSessionsSignal(t *testing.T, now time.Time, data SourceData) Signal {
	t.Helper()
	result, err := BuildPreview(now, data, testHasher, nil)
	if err != nil || len(result.Payloads) == 0 || result.Payloads[0].SessionsSnapshot == nil {
		t.Fatalf("failed to build the session snapshot: %v", err)
	}
	return result.Payloads[0].SessionsSnapshot.Items[0].Signal
}
