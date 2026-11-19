package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

// Aceite L-EVENTOS-A (Claude, 19/11). Não editar.

func aceiteEvCount(t *testing.T, j *journey, query string, args ...any) int {
	t.Helper()
	var n int
	if err := j.st.unit.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func aceiteEvSave(t *testing.T, j *journey, snap pulse.Snapshot, at time.Time) {
	t.Helper()
	if err := j.st.SavePresence(context.Background(), companyX, snap, at); err != nil {
		t.Fatal(err)
	}
}

func aceiteEvStatus(target equipment.PPTarget, state pulse.State, at time.Time) pulse.DeviceStatus {
	status := pulse.DeviceStatus{Address: target.Device.Address, State: state, CheckedAt: at, LastReply: at}
	if state != pulse.Unknown {
		status.Since = at
	}
	return status
}

func aceiteEvOnly(target equipment.PPTarget, network pulse.Network, state pulse.State, at time.Time) pulse.Snapshot {
	devices := map[string]pulse.DeviceStatus{target.Device.ID: aceiteEvStatus(target, state, at)}
	return pulse.Snapshot{Network: network, Devices: devices}
}

// aceiteEvNetworkEvent: perda vira um único evento da empresa, aberto e depois
// fechado, sem nenhum OFFLINE do equipamento no período.
func aceiteEvNetworkEvent(t *testing.T, network pulse.Network, kind string) {
	j, a := ppStoreSetup(t)
	at := time.Now().UTC().Add(-time.Hour)
	aceiteEvSave(t, j, aceiteEvOnly(a, pulse.NetworkOK, pulse.Online, at), at)
	for i := 1; i <= 3; i++ {
		lost := at.Add(time.Duration(i) * time.Minute)
		aceiteEvSave(t, j, aceiteEvOnly(a, network, pulse.Unknown, lost), lost)
	}
	open := "SELECT COUNT(*) FROM events WHERE kind=? AND ended_at=''"
	if n := aceiteEvCount(t, j, open, kind); n != 1 {
		t.Fatalf("%s aberto: %d eventos, esperado 1", kind, n)
	}
	back := at.Add(5 * time.Minute)
	aceiteEvSave(t, j, aceiteEvOnly(a, pulse.NetworkOK, pulse.Online, back), back)
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind=? AND ended_at<>''", kind); n != 1 {
		t.Fatalf("%s fechado: %d eventos, esperado 1", kind, n)
	}
	if n := aceiteEvCount(t, j, open, kind); n != 0 {
		t.Fatalf("%s continua aberto", kind)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE device_id=? AND kind='OFFLINE'", a.Device.ID); n != 0 {
		t.Fatalf("%d OFFLINE gravados durante %s", n, kind)
	}
}

func TestAceiteEventosSemAcessoDaBordaUmEvento(t *testing.T) {
	aceiteEvNetworkEvent(t, pulse.EdgeUnreachable, "NO_EDGE_ACCESS")
}

func TestAceiteEventosColetorSemRedeUmEvento(t *testing.T) {
	aceiteEvNetworkEvent(t, pulse.NoResponse, "NO_NETWORK")
}

func aceiteEvPair(a, b equipment.PPTarget, state pulse.State, at time.Time, bursts []pulse.Burst) pulse.Snapshot {
	return pulse.Snapshot{Network: pulse.NetworkOK, Bursts: bursts, Devices: map[string]pulse.DeviceStatus{
		a.Device.ID: aceiteEvStatus(a, state, at), b.Device.ID: aceiteEvStatus(b, state, at)}}
}

func TestAceiteEventosRajadaMarcaOsOffline(t *testing.T) {
	j, a := ppStoreSetup(t)
	b := elsewherePeer(t, j, a)
	at := time.Now().UTC().Add(-time.Hour)
	aceiteEvSave(t, j, aceiteEvPair(a, b, pulse.Online, at, nil), at)
	down := at.Add(time.Minute)
	burst := []pulse.Burst{{Start: at.Add(10 * time.Second), Members: []string{a.Device.ID, b.Device.ID}}}
	aceiteEvSave(t, j, aceiteEvPair(a, b, pulse.Offline, down, burst), down)
	aceiteEvSave(t, j, aceiteEvPair(a, b, pulse.Offline, down.Add(time.Minute), burst), down.Add(time.Minute))
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM network_events WHERE kind='BURST' AND ended_at=''"); n != 1 {
		t.Fatalf("rajada aberta: %d, esperado 1", n)
	}
	marked := "SELECT COUNT(*) FROM events WHERE kind='OFFLINE'" +
		" AND burst_id=(SELECT id FROM network_events WHERE kind='BURST')"
	if n := aceiteEvCount(t, j, marked); n != 2 {
		t.Fatalf("OFFLINE marcados na rajada: %d, esperado 2", n)
	}
	back := down.Add(3 * time.Minute)
	aceiteEvSave(t, j, aceiteEvPair(a, b, pulse.Online, back, nil), back)
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM network_events WHERE kind='BURST' AND ended_at<>''"); n != 1 {
		t.Fatal("rajada não fechou quando todos voltaram")
	}
}

func TestAceiteEventosRetencaoDeUmAno(t *testing.T) {
	if pulse.HistoryRetention != 365*24*time.Hour {
		t.Fatalf("retenção %v, esperado 1 ano", pulse.HistoryRetention)
	}
	j, a := ppStoreSetup(t)
	now := time.Now().UTC()
	for _, age := range []time.Duration{400 * 24 * time.Hour, 300 * 24 * time.Hour} {
		at := now.Add(-age)
		aceiteEvSave(t, j, aceiteEvOnly(a, pulse.NoResponse, pulse.Unknown, at), at)
		aceiteEvSave(t, j, aceiteEvOnly(a, pulse.NetworkOK, pulse.Online, at.Add(time.Minute)), at.Add(time.Minute))
	}
	aceiteEvSave(t, j, aceiteEvOnly(a, pulse.NetworkOK, pulse.Online, now), now)
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='NO_NETWORK'"); n != 1 {
		t.Fatalf("eventos NO_NETWORK: %d, esperado 1 (o de 400 dias sai, o de 300 fica)", n)
	}
}

func TestAceiteEventosVisaoUnica(t *testing.T) {
	j, _ := ppStoreSetup(t)
	rows, err := j.st.unit.QueryContext(context.Background(), "SELECT device_id,subject,kind,started_at,ended_at,"+
		"before_value,after_value,reason,source,collector,burst_id FROM events LIMIT 0")
	if err != nil {
		t.Fatal("visão única events ausente ou incompleta:", err)
	}
	if err = rows.Close(); err != nil {
		t.Fatal(err)
	}
}
