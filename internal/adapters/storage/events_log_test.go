package storage

import (
	"context"
	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"testing"
	"time"
)

func TestAPClientsLostDebouncedTenMinutes(t *testing.T) {
	t.Parallel()
	j, base := ppStoreSetup(t)
	ctx := context.Background()
	apID := uuid.NewString()
	ap := base.Device
	ap.ID, ap.Name, ap.Identity, ap.Role, ap.Address = apID, "AP-Norte", "AP-Norte", equipment.RoleAP, "198.51.100.20"
	code := j.st.UpdateEquipment(ctx, companyX, func(state *equipment.State) equipment.Code {
		state.Devices = append(state.Devices, ap)
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
	target := equipment.PPTarget{Installation: base.Installation, Device: ap, Credential: base.Credential}
	t0 := time.Now().UTC().Add(-30 * time.Minute).Truncate(time.Second)
	save := func(offset time.Duration, clients int) {
		t.Helper()
		r := pulse.Reading{Identity: "AP-Norte", At: t0.Add(offset), Clients: clients, Uptime: time.Hour + offset}
		if c := j.st.SavePulseReading(ctx, companyX, target, r); c != equipment.OK {
			t.Fatal(c)
		}
	}
	save(0, 18)
	save(time.Minute, 4)
	save(4*time.Minute, 16)
	save(5*time.Minute, 3)
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE device_id=? AND kind='AP_CLIENTS_LOST'", apID); n != 1 {
		t.Fatalf("expected 1 AP_CLIENTS_LOST within 10 min debounce, got %d", n)
	}
	save(11*time.Minute, 16)
	save(12*time.Minute, 3)
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE device_id=? AND kind='AP_CLIENTS_LOST'", apID); n != 2 {
		t.Fatalf("expected 2 AP_CLIENTS_LOST after 10 min debounce, got %d", n)
	}
}

func TestRadioLinkAPChangeRecordsEventOnlyAfterFirstLink(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	obs := ppSynthetic(t, j, target, 1, "cliente-troca-ap")
	ap1, ap2, cpe := uuid.NewString(), uuid.NewString(), uuid.NewString()
	code := j.st.UpdateEquipment(ctx, companyX, func(state *equipment.State) equipment.Code {
		a1, a2, c := target.Device, target.Device, target.Device
		a1.ID, a1.Name, a1.Identity, a1.Role, a1.Address = ap1, "AP-Norte", "AP-Norte", equipment.RoleAP, "198.51.100.31"
		a2.ID, a2.Name, a2.Identity, a2.Role, a2.Address = ap2, "AP-Sul", "AP-Sul", equipment.RoleAP, "198.51.100.32"
		c.ID, c.Name, c.Role, c.Address = cpe, "CPE-1", equipment.RoleCPE, obs.Rows[0].Address
		state.Devices = append(state.Devices, a1, a2, c)
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
	src := equipment.PPInput{DeviceID: target.Device.ID, ObservationID: obs.ID, RowID: obs.Rows[0].ID}
	link := equipment.RadioLink{Concentrator: target.Device.ID, Scope: equipment.PPScope, Login: obs.Rows[0].Login,
		AP: ap1, CPE: cpe, MAC: "02:00:00:00:00:01", Interface: "wlan1", BSSID: "02:00:00:00:00:02",
		Origin: "manual", Evidence: "initial", At: "2026-11-19T12:00:00Z"}
	if c := j.st.SaveRadioLink(ctx, companyX, link, uuid.NewString(), src); c != equipment.OK {
		t.Fatal(c)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='AP_CHANGED'"); n != 0 {
		t.Fatalf("first link must not emit AP_CHANGED, got %d", n)
	}
	link.AP, link.At = ap2, "2026-11-19T12:05:00Z"
	if c := j.st.SaveRadioLink(ctx, companyX, link, uuid.NewString(), src); c != equipment.OK {
		t.Fatal(c)
	}
	rows, total, c := j.st.ListEvents(ctx, companyX, equipment.EventQuery{DeviceID: cpe, Kind: "AP_CHANGED"})
	if c != equipment.OK || total != 1 || len(rows) != 1 {
		t.Fatalf("expected 1 AP_CHANGED event, got code=%s total=%d rows=%+v", c, total, rows)
	}
	if rows[0].Subject != "cliente-troca-ap" || rows[0].Before != "AP-Norte" || rows[0].After != "AP-Sul" {
		t.Fatalf("unexpected AP_CHANGED payload: %+v", rows[0])
	}
}

func TestConfirmedWalletRemovalAppearsInEventsView(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	// ignored: test fixture insert verifies only error.
	_, err := j.st.unit.ExecContext(ctx,
		`INSERT INTO ppp_secret_removals(device_id,login,entry_json,missing_at,removed_at)
		 VALUES(?,'pendente','{}',?,NULL),(?,'confirmado','{}',?,?)`,
		target.Device.ID, equipment.PPTime(now.Add(-5*time.Minute)),
		target.Device.ID, equipment.PPTime(now.Add(-4*time.Minute)), equipment.PPTime(now))
	if err != nil {
		t.Fatal(err)
	}
	rows, total, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{Kind: "WALLET_REMOVED"})
	if code != equipment.OK || total != 1 || len(rows) != 1 {
		t.Fatalf("expected 1 confirmed WALLET_REMOVED, got code=%s total=%d rows=%+v", code, total, rows)
	}
	if rows[0].Subject != "confirmado" || rows[0].Source != equipment.EventSourceInferred {
		t.Fatalf("unexpected WALLET_REMOVED row: %+v", rows[0])
	}
}

func TestListEventsExpandsPortKindAndPaginates(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	t0 := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	dlog := equipment.DeviceLog{
		Lines: []equipment.LogLine{
			{ID: 1, At: t0, Topics: "interface,info", Message: "ether7 link up (speed 1G, full duplex)"},
			{ID: 2, At: t0.Add(time.Minute), Topics: "interface,info", Message: "ether7 link down"},
			{ID: 3, At: t0.Add(2 * time.Minute), Topics: "interface,info", Message: "ether7 link up (speed 100M, full duplex)"},
		},
		MaxID:   3,
		Limited: true,
	}
	if c := j.st.SaveDeviceLog(ctx, companyX, target, dlog); c != equipment.OK {
		t.Fatal(c)
	}
	rows, total, code := j.st.ListEvents(ctx, companyX, equipment.EventQuery{Kind: "PORT", Limit: 2, Offset: 0})
	if code != equipment.OK || total != 3 || len(rows) != 2 {
		t.Fatalf("expected 3 distinct port events with page size 2, got code=%s total=%d len=%d", code, total, len(rows))
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='LOG_GAP' AND source='router_log'"); n != 0 {
		t.Fatalf("expected 0 LOG_GAP events on first read, got %d", n)
	}
}
