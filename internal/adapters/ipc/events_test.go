package ipc

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/pulse"
	"testing"
	"time"
)

func TestEventsListReadOnlyFiltersAndPagination(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	target, code := fx.store.ReadPPTarget(ctx, fx.companyID, fx.concID, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	now := time.Now().UTC().Truncate(time.Second)
	dlog := equipment.DeviceLog{
		Lines: []equipment.LogLine{
			{ID: 1, At: now.Add(-10 * 24 * time.Hour), Topics: "interface,info", Message: "ether7 link up (speed 1G, full duplex)"},
			{ID: 2, At: now.Add(-2 * time.Hour), Topics: "interface,info", Message: "ether7 link down"},
			{ID: 3, At: now.Add(-time.Hour), Topics: "interface,info", Message: "ether7 link up (speed 100M, full duplex)"},
		},
		MaxID:   3,
		Limited: true,
	}
	if c := fx.store.SaveDeviceLog(ctx, fx.companyID, target, dlog); c != equipment.OK {
		t.Fatal(c)
	}
	call := func(in equipment.EventsInput) *equipment.EventsView {
		t.Helper()
		resp := fx.uiClient.Call(ctx, Request{
			Op:                 "events.list",
			ExpectedProfile:    fx.uiClient.profile,
			ExpectedActivation: fx.uiClient.activation,
			Events:             &in,
		})
		if resp.Code != foundation.OK || resp.Data == nil || resp.Data.Events == nil {
			t.Fatalf("events.list %+v failed: code=%s data=%+v", in, resp.Code, resp.Data)
		}
		return resp.Data.Events
	}
	recent := call(equipment.EventsInput{Period: equipment.EventPeriod24h, Kind: "PORT", Limit: 1})
	if recent.Total != 2 || len(recent.Rows) != 1 || !recent.More || len(recent.Devices) < 2 {
		t.Fatalf("24h PORT page: total=%d len=%d more=%v devices=%d",
			recent.Total, len(recent.Rows), recent.More, len(recent.Devices))
	}
	if recent.Rows[0].Device == "" {
		t.Fatalf("expected device display name in event row: %+v", recent.Rows[0])
	}
	month := call(equipment.EventsInput{
		Period: equipment.EventPeriod30d, DeviceID: fx.concID, Source: equipment.EventSourceRouterLog,
	})
	if month.Total != 3 {
		t.Fatalf("30d router_log expected 3 distinct port events (PORT_UP old + PORT_DOWN + PORT_SPEED), got %d", month.Total)
	}
}

func TestInspectorEventsShowsUnifiedNewKinds(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	target, code := fx.store.ReadPPTarget(ctx, fx.companyID, fx.concID, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	now := time.Now().UTC().Truncate(time.Second)
	for i, ser := range []string{"SER-A", "SER-B"} {
		r := pulse.Reading{Identity: "Concentrador-Teste", Serial: ser, At: now.Add(time.Duration(i+1) * time.Second),
			Uptime: time.Hour + time.Duration(i)*time.Second}
		if c := fx.store.SavePulseReading(ctx, fx.companyID, target, r); c != equipment.OK {
			t.Fatal(c)
		}
	}
	dlog := equipment.DeviceLog{
		Lines:   []equipment.LogLine{{ID: 1, At: now.Add(-time.Minute), Topics: "interface,info", Message: "ether7 link down"}},
		MaxID:   1,
		Limited: true,
	}
	if c := fx.store.SaveDeviceLog(ctx, fx.companyID, target, dlog); c != equipment.OK {
		t.Fatal(c)
	}
	events, fcode := fx.inspector.Events(ctx, "Concentrador-Teste", 24*time.Hour, "", false)
	if fcode != foundation.OK {
		t.Fatal(fcode)
	}
	seen := map[string]bool{}
	for _, ev := range events {
		seen[ev.Kind] = true
	}
	for _, want := range []string{"PORT_DOWN", "REPLACED"} {
		if !seen[want] {
			t.Fatalf("inspector events missing %s: %+v", want, events)
		}
	}
	if seen["LOG_GAP"] {
		t.Fatalf("first read must not emit LOG_GAP: %+v", events)
	}
	onlyPort, fcode := fx.inspector.Events(ctx, "Concentrador-Teste", 24*time.Hour, "PORT_DOWN", false)
	if fcode != foundation.OK || len(onlyPort) != 1 || onlyPort[0].Kind != "PORT_DOWN" {
		t.Fatalf("filtered inspector events: code=%s events=%+v", fcode, onlyPort)
	}
}

func TestDiagnosticEventsReadDetectorEpisodeAndSubjectThroughIPC(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := t.Context()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	target, code := fx.store.ReadPPTarget(ctx, fx.companyID, fx.concID, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	now := time.Now().UTC().Truncate(time.Second)
	log := equipment.DeviceLog{MaxID: 3}
	for i := 1; i <= 3; i++ {
		log.Lines = append(log.Lines, equipment.LogLine{ID: uint64(i), At: now.Add(-time.Duration(i) * time.Minute),
			Topics: "pppoe,ppp,info", Message: "user fixture-login authentication failed"})
	}
	if code := fx.store.SaveDeviceLog(ctx, fx.companyID, target, log); code != equipment.OK {
		t.Fatal(code)
	}
	if code := fx.store.RunEventDetectors(ctx, fx.companyID, now); code != equipment.OK {
		t.Fatal(code)
	}
	rows, result := fx.inspector.AIDiagnosticEvents(ctx, fx.concID, 24*time.Hour, "PPP_AUTH_REFUSED")
	if result != foundation.OK || len(rows) != 1 || rows[0].State != equipment.EventOpen || rows[0].Login != "fixture-login" {
		t.Fatalf("diagnostic episode %s: %+v", result, rows)
	}
}
