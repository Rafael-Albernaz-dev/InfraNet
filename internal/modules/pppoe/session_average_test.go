package pppoe

import (
	"testing"
	"time"
)

func TestCounterMeanCoversAllSessionsAndKeepsNewOrResetUnknown(t *testing.T) {
	old := []PPTunnel{}
	now := []PPTunnel{}
	rows := []PPRow{}
	for _, name := range []string{"positive", "reset", "new"} {
		r := PPRow{Login: name}
		rows = append(rows, r)
		rx, tx := uint64(100), uint64(200)
		afterRX, afterTX := uint64(160), uint64(320)
		if name == "reset" {
			afterRX, afterTX = 1, 1
		}
		before := PPTunnel{ID: name, Name: "<pppoe-" + name + ">", Login: name, Caller: "MAC", Address: "192.0.2.1", RX: &rx, TX: &tx,
			Sample: PPInterval{Known: true,
				Min: 0,
				Max: 0},
			Uptime: PPInterval{Known: true,
				Min: int64(time.Hour),
				Max: int64(time.Hour)},
			RouterUptime: PPInterval{Known: true,
				Min: int64(2 * time.Hour),
				Max: int64(2 * time.Hour)}}
		after := before
		after.RX, after.TX = &afterRX, &afterTX
		after.Sample = PPInterval{Known: true, Min: int64(time.Minute), Max: int64(time.Minute)}
		after.Uptime.Min += int64(time.Minute)
		after.Uptime.Max = after.Uptime.Min
		after.RouterUptime.Min += int64(time.Minute)
		after.RouterUptime.Max = after.RouterUptime.Min
		if name != "new" {
			old = append(old, before)
		}
		now = append(now, after)
	}
	AverageSessions(rows, old, now)
	if rows[0].Download == nil ||
		rows[0].Download.Min > 16 ||
		rows[0].Download.Max < 16 ||
		rows[0].Upload == nil ||
		rows[0].Upload.Min > 8 ||
		rows[0].Upload.Max < 8 {
		t.Fatal(rows[0])
	}
	if rows[0].Context == nil {
		t.Fatal("known interface was not associated")
	}
	if rows[0].Context.Service != "" {
		t.Fatal("protocol was invented as server service", rows[0].Context)
	}
	for _, r := range rows[1:] {
		if r.Download != nil || r.Upload != nil {
			t.Fatal("unknown became zero", r)
		}
	}
}

func TestAverageSessionsDoesNotWriteTunnelNameIntoContextInterface(t *testing.T) {
	mtu := uint64(1492)
	rows := []PPRow{{Login: "ana", State: "ONLINE"}}
	now := []PPTunnel{{ID: "*A", Name: "<pppoe-ana>", MTU: &mtu}}
	AverageSessions(rows, nil, now)
	if rows[0].MTU == nil || *rows[0].MTU != 1492 {
		t.Fatalf("expected MTU 1492, got %+v", rows[0].MTU)
	}
	if rows[0].Context == nil || rows[0].Context.Association != "associated" || rows[0].Context.Interface != "" {
		t.Fatalf("expected associated context without tunnel interface, got %+v", rows[0].Context)
	}
}

func TestAverageSessionsKeepsMTUAndRateAcrossCyclesWithVLANContext(t *testing.T) {
	mtu := uint64(1492)
	vlanID := 100
	rx1, tx1 := uint64(100), uint64(200)
	rx2, tx2 := uint64(160), uint64(320)
	base := PPTunnel{
		ID: "*A", Name: "<pppoe-ana>", Login: "ana", Caller: "AA:BB:CC:DD:EE:01",
		Address: "198.51.100.1", RX: &rx1, TX: &tx1, MTU: &mtu,
		Sample:       PPInterval{Known: true, Min: 0, Max: 0},
		Uptime:       PPInterval{Known: true, Min: int64(time.Hour), Max: int64(time.Hour)},
		RouterUptime: PPInterval{Known: true, Min: int64(2 * time.Hour), Max: int64(2 * time.Hour)},
	}
	next := base
	next.RX, next.TX = &rx2, &tx2
	next.Sample = PPInterval{Known: true, Min: int64(time.Minute), Max: int64(time.Minute)}
	next.Uptime.Min += int64(time.Minute)
	next.Uptime.Max = next.Uptime.Min
	next.RouterUptime.Min += int64(time.Minute)
	next.RouterUptime.Max = next.RouterUptime.Min
	vlanTunnel := PPTunnel{ID: "*V", Name: "vlan100"}

	obs1 := &PPObservation{
		Provenance: PPProvenance{Version: "7.2", RouterUptime: base.RouterUptime},
		Rows: []PPRow{{
			ID: "r1", RemoteID: "*1", SessionID: "0x81", Login: "ana", State: "ONLINE",
			Context: &PPContext{Association: "associated", Interface: "vlan100", Service: "fibra", VLAN: &vlanID},
		}},
	}
	AverageSessions(obs1.Rows, nil, []PPTunnel{base, vlanTunnel})
	if obs1.Rows[0].MTU == nil || *obs1.Rows[0].MTU != 1492 {
		t.Fatalf("expected MTU 1492 on cycle 1, got %+v", obs1.Rows[0].MTU)
	}

	obs2 := &PPObservation{
		Provenance: PPProvenance{Version: "7.2", RouterUptime: next.RouterUptime},
		Rows:       []PPRow{{ID: "r1", RemoteID: "*1", SessionID: "0x81", Login: "ana", State: "ONLINE"}},
	}
	CarryObservationContext(obs1, obs2)
	AverageSessions(obs2.Rows, []PPTunnel{base, vlanTunnel}, []PPTunnel{next, vlanTunnel})
	row := obs2.Rows[0]
	if row.MTU == nil || *row.MTU != 1492 {
		t.Fatalf("expected MTU 1492 on cycle 2 with VLAN context, got %+v", row.MTU)
	}
	if row.Download == nil || row.Upload == nil {
		t.Fatalf("expected 60s rate on cycle 2 with VLAN context, got down=%v up=%v", row.Download, row.Upload)
	}
	if row.Context == nil || row.Context.Interface != "vlan100" {
		t.Fatalf("expected Context.Interface to remain server VLAN, got %+v", row.Context)
	}
}

func TestAverageSessionsUsesNewSessionMTUAfterReconnect(t *testing.T) {
	oldMTU, newMTU := uint64(1492), uint64(1480)
	vlanID := 100
	rx1, tx1 := uint64(100), uint64(200)
	rx2, tx2 := uint64(10), uint64(20)
	t1 := PPTunnel{
		ID: "*A", Name: "<pppoe-ana>", Login: "ana", Caller: "AA:BB:CC:DD:EE:01",
		Address: "198.51.100.1", RX: &rx1, TX: &tx1, MTU: &oldMTU,
		Sample:       PPInterval{Known: true, Min: 0, Max: 0},
		Uptime:       PPInterval{Known: true, Min: int64(time.Hour), Max: int64(time.Hour)},
		RouterUptime: PPInterval{Known: true, Min: int64(2 * time.Hour), Max: int64(2 * time.Hour)},
	}
	t2 := t1
	t2.ID = "*B"
	t2.RX, t2.TX = &rx2, &tx2
	t2.MTU = &newMTU
	t2.Sample = PPInterval{Known: true, Min: int64(time.Minute), Max: int64(time.Minute)}
	t2.Uptime = PPInterval{Known: true, Min: int64(5 * time.Second), Max: int64(5 * time.Second)}
	t2.RouterUptime = PPInterval{Known: true, Min: int64(2*time.Hour + time.Minute), Max: int64(2*time.Hour + time.Minute)}

	obs1 := &PPObservation{
		Provenance: PPProvenance{Version: "7.2", RouterUptime: t1.RouterUptime},
		Rows: []PPRow{{
			ID: "r1", RemoteID: "*1", SessionID: "0x81", Login: "ana", State: "ONLINE", MTU: &oldMTU,
			Context: &PPContext{Association: "associated", Interface: "vlan100", VLAN: &vlanID},
		}},
	}
	obs2 := &PPObservation{
		Provenance: PPProvenance{Version: "7.2", RouterUptime: t2.RouterUptime},
		Rows:       []PPRow{{ID: "r2", RemoteID: "*2", SessionID: "0x82", Login: "ana", State: "ONLINE"}},
	}
	CarryObservationContext(obs1, obs2)
	AverageSessions(obs2.Rows, []PPTunnel{t1}, []PPTunnel{t2})
	if obs2.Rows[0].MTU == nil || *obs2.Rows[0].MTU != 1480 {
		t.Fatalf("expected new session MTU 1480, got %+v", obs2.Rows[0].MTU)
	}
	if obs2.Rows[0].Context != nil && obs2.Rows[0].Context.VLAN != nil {
		t.Fatalf("expected reconnected session not to inherit previous VLAN context, got %+v", obs2.Rows[0].Context)
	}
	if obs2.Rows[0].Download != nil || obs2.Rows[0].Upload != nil {
		t.Fatalf("expected no rate across reconnected sessions, got %+v", obs2.Rows[0])
	}
}

func TestAverageSessionsUsesStaticCounterIdentityWithoutInventingVLAN(t *testing.T) {
	mtu, rx, tx := uint64(1480), uint64(100), uint64(200)
	before := PPTunnel{
		ID: "pppoe-in42", Name: "pppoe-in42", Login: "fixture", MTU: &mtu, RX: &rx, TX: &tx,
		Sample:       PPInterval{Known: true, Min: 0, Max: 0},
		Uptime:       PPInterval{Known: true, Min: int64(time.Hour), Max: int64(time.Hour)},
		RouterUptime: PPInterval{Known: true, Min: int64(time.Hour), Max: int64(time.Hour)},
	}
	newRx, newTx := uint64(160), uint64(320)
	next := before
	next.RX, next.TX = &newRx, &newTx
	next.Sample = PPInterval{Known: true, Min: int64(time.Minute), Max: int64(time.Minute)}
	next.Uptime.Min, next.Uptime.Max = int64(time.Hour+time.Minute), int64(time.Hour+time.Minute)
	next.RouterUptime = next.Uptime
	rows := []PPRow{{Login: "fixture", State: "ONLINE"}}
	AverageSessions(rows, []PPTunnel{before}, []PPTunnel{next})
	row := rows[0]
	if row.MTU == nil || *row.MTU != 1480 || row.Download == nil || row.Upload == nil {
		t.Fatalf("static sample did not produce a rate and MTU: %+v", row)
	}
	if row.Context == nil || row.Context.Interface != "" {
		t.Fatalf("subscriber interface may not substitute a VLAN: %+v", row.Context)
	}
}
