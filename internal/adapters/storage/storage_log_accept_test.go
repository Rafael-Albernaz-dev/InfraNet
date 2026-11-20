package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
)

// Aceite L-EVENTOS-B (Claude, 19/11). Não editar. Usa aceiteEvCount (aceite da L-EVENTOS-A).
// A queda vista pelo coletor ganha o motivo do log do concentrador, nas duas
// ordens (log antes ou depois da queda), com a hora exata do log.

func aceiteLogSave(t *testing.T, j *journey, target equipment.PPTarget, lines ...equipment.LogLine) {
	t.Helper()
	log := equipment.DeviceLog{Lines: lines, MaxID: uint64(len(lines))}
	if c := j.st.SaveDeviceLog(context.Background(), companyX, target, log); c != equipment.OK {
		t.Fatal(c)
	}
}

func aceiteLogDrop(login string, at time.Time) equipment.LogLine {
	return equipment.LogLine{ID: 1, At: at, Topics: "pppoe,ppp,info",
		Message: "<pppoe-" + login + ">: terminating... - peer is not responding"}
}

func aceiteLogHistory(t *testing.T, j *journey, login string) (string, string) {
	t.Helper()
	var reason, ended string
	err := j.st.unit.QueryRow("SELECT reason,disconnected_at FROM session_history WHERE login=? AND kind='session' "+
		"AND disconnected_at<>'' ORDER BY id DESC LIMIT 1", login).Scan(&reason, &ended)
	if err != nil {
		t.Fatal(err)
	}
	return reason, ended
}

func TestAceiteLogMotivoChegaDepoisDaQueda(t *testing.T) {
	j, target := ppStoreSetup(t)
	drop := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	_, err := j.st.unit.Exec("INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,"+
		"reason,row_json) VALUES(?,'ana','k1','session',?,?,?,'{}')", target.Device.ID,
		equipment.PPTime(drop.Add(-time.Hour)), equipment.PPTime(drop.Add(50*time.Second)), pppoe.UnknownDisconnectReason)
	if err != nil {
		t.Fatal(err)
	}
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", drop), aceiteLogDrop("bia", drop.Add(-10*time.Minute)))
	reason, ended := aceiteLogHistory(t, j, "ana")
	if reason != "A CPE parou de responder" || ended != equipment.PPTime(drop) {
		t.Fatalf("queda sem o motivo ou a hora do log: %q %q", reason, ended)
	}
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", drop))
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM session_history WHERE login='ana'"); n != 1 {
		t.Fatalf("a mesma linha de log lida de novo mexeu no histórico: %d linhas", n)
	}
}

func TestAceiteLogMotivoChegaAntesDaQueda(t *testing.T) {
	j, target := ppStoreSetup(t)
	ppSynthetic(t, j, target, 1, "ana")
	logAt := time.Now().UTC().Add(-20 * time.Second).Truncate(time.Second)
	aceiteLogSave(t, j, target, aceiteLogDrop("ana", logAt))
	ppSynthetic(t, j, target, 1, "outro")
	reason, ended := aceiteLogHistory(t, j, "ana")
	if reason != "A CPE parou de responder" || ended != equipment.PPTime(logAt) {
		t.Fatalf("queda gravada depois do log ficou sem o motivo: %q %q", reason, ended)
	}
}

func TestAceiteLogPortaCaiuEMudouDeVelocidade(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	link := func(at time.Time, msg string) equipment.LogLine {
		return equipment.LogLine{ID: 1, At: at, Topics: "interface,info", Message: msg}
	}
	lines := []equipment.LogLine{link(t0, "ether7 link up (speed 1G, full duplex)"),
		link(t0.Add(time.Minute), "ether7 link down"),
		link(t0.Add(2*time.Minute), "ether7 link up (speed 100M, full duplex)")}
	aceiteLogSave(t, j, target, lines...)
	aceiteLogSave(t, j, target, lines...)
	q := "SELECT COUNT(*) FROM events WHERE device_id=? AND subject='ether7' AND kind=? AND source='router_log'"
	if n := aceiteEvCount(t, j, q, target.Device.ID, "PORT_DOWN"); n != 1 {
		t.Fatalf("PORT_DOWN: %d, esperado 1 (sem duplicar na releitura)", n)
	}
	var before, after string
	err := j.st.unit.QueryRow("SELECT before_value,after_value FROM events WHERE subject='ether7' AND kind='PORT_SPEED'").
		Scan(&before, &after)
	if err != nil || before != "1G full" || after != "100M full" {
		t.Fatalf("mudança de velocidade: %q → %q (%v)", before, after, err)
	}
}

// A visão de eventos fica num padrão só: tipos em maiúsculas, inclusive os antigos.
func TestAceiteLogTiposDosEventosNumPadraoSo(t *testing.T) {
	j, target := ppStoreSetup(t)
	_, err := j.st.unit.Exec("INSERT INTO device_equipment_events(device_id,stamp,at,kind,name,row_json) "+
		"VALUES(?,?,?,'reboot','','{}')", target.Device.ID, equipment.PPTime(time.Now()), time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	ppSynthetic(t, j, target, 1, "ana")
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind<>upper(kind)"); n != 0 {
		t.Fatalf("%d eventos com tipo fora do padrão", n)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='REBOOT'"); n != 1 {
		t.Fatal("reinício antigo sumiu da visão")
	}
}
