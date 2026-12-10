package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestSessionSignalSortUsesRegistrationAndAlwaysPutsMissingLast(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	observation := ppSynthetic(t, j, target, 4)
	ap := target.Device
	reading := seedSignalSortStations(t, j, observation, ap.ID)
	reading.DeviceID, reading.Revision = ap.ID, ap.Revision
	reading.CredentialRevision, reading.Connection = target.Credential.Metadata.Revision, equipment.PPConnection(ap)
	body, err := json.Marshal(reading)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.st.unit.Exec("INSERT INTO radio_current VALUES(?,?,?,?)", ap.ID, "registration", body, len(body)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, column := range []string{"signal_ap", "signal_cpe"} {
		for _, desc := range []bool{false, true} {
			result, code := j.st.PPPage(ctx, companyX, equipment.PPInput{DeviceID: ap.ID, ObservationID: observation.ID,
				Query: &equipment.PPQuery{PageSize: 50, Sort: column, Desc: desc}})
			want := []string{"synthetic-1", "synthetic-0"}
			if desc {
				want[0], want[1] = want[1], want[0]
			}
			assertRegistrationOrder(t, result.Rows, code, want, reading.RegistrationAt)
		}
	}
	catalog, code := j.st.PPPCatalogObservation(ctx, companyX, ap.ID, observation.ID)
	if code != equipment.OK || catalog.Rows[0].APSignal == nil || *catalog.Rows[0].APSignal.RX != -65 {
		t.Fatal("catalog did not project saved AP Registration", code)
	}
	assertExpiredStationSignals(t, j, observation, ap.ID)
}

func assertExpiredStationSignals(t *testing.T, j *journey, o *equipment.PPObservation, ap string) {
	t.Helper()
	at := equipment.PPTime(time.Now().Add(-16 * time.Minute))
	if _, err := j.st.unit.Exec("UPDATE radio_current SET body=json_set(body,'$.registration_at',?) WHERE device_id=?", at, ap); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	page, code := j.st.PPPage(ctx, companyX, equipment.PPInput{DeviceID: ap, ObservationID: o.ID,
		Query: &equipment.PPQuery{PageSize: 50, Sort: "signal_ap"}})
	if code != equipment.OK || len(page.Rows) != 4 {
		t.Fatal("expired signal made the page unavailable", code)
	}
	catalog, code := j.st.PPPCatalogObservation(ctx, companyX, ap, o.ID)
	if code != equipment.OK || len(catalog.Rows) != 4 {
		t.Fatal("expired signal made the catalog unavailable", code)
	}
	for _, rows := range [][]equipment.PPRow{page.Rows, catalog.Rows} {
		for _, row := range rows {
			if row.APStation == nil {
				continue
			}
			if got := row.APSignal; got == nil || got.At != at || got.RX != nil || got.TX != nil {
				t.Fatal("expired signal should keep only its date", row.Login, got)
			}
		}
	}
}

func assertRegistrationOrder(t *testing.T, rows []equipment.PPRow, code equipment.Code, want []string, at string) {
	t.Helper()
	if code != equipment.OK || len(rows) != 4 {
		t.Fatal("signal sort did not return a page", code, len(rows))
	}
	for i, login := range want {
		row := rows[i]
		if row.Login != login || row.APSignal == nil || row.APSignal.RX == nil || row.APSignal.TX == nil ||
			row.APSignal.At != at {
			t.Fatal("wrong Registration or order", i, row.Login, row.APSignal)
		}
	}
	for _, row := range rows[2:] {
		if row.APSignal != nil && (row.APSignal.RX != nil || row.APSignal.TX != nil) {
			t.Fatal("missing signals did not sort last")
		}
	}
}

func seedSignalSortStations(t *testing.T, j *journey, o *equipment.PPObservation, ap string) (r equipment.RadioReading) {
	t.Helper()
	r = equipment.RadioReading{Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP", Compatible: true,
		At: "2026-11-10T14:00:00Z", RegistrationAt: equipment.PPTime(time.Now().Add(-14 * time.Minute))}
	const bssid = "02:00:5E:00:10:01"
	for i, row := range o.Rows {
		login := fmt.Sprintf("synthetic-%d", i)
		if _, err := j.st.unit.Exec("UPDATE pppoe_rows SET login=? WHERE observation_id=? AND row_id=?", login, o.ID, row.ID); err != nil {
			t.Fatal(err)
		}
		if i == 3 {
			continue
		}
		mac := fmt.Sprintf("02:00:5E:00:00:%02d", i)
		_, err := j.st.unit.Exec(`INSERT INTO radio_links VALUES(?,?,?,json_object('ap_id',?,'mac',?,'interface','wlan1','bssid',?))`,
			ap, equipment.PPScope, login, ap, mac, bssid)
		if err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			r.Clients = append(r.Clients, equipment.RadioClient{MAC: mac, Interface: "wlan1", BSSID: bssid,
				Metrics: []equipment.RadioMetric{
					{Name: "signal", Value: -65 - float64(i), Unit: "dBm", Quality: "observed"},
					{Name: "remote_signal", Value: -57 - float64(i), Unit: "dBm", Quality: "observed"},
				}})
		}
	}
	return r
}
