package storage

import (
	"context"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

// Aceite L-LOG (Claude, 19/11). Não editar. Usa aceiteLogSave (aceite da L-EVENTOS-B).
// O log lido fica 90 dias; a mesma mensagem em até 1 h ocupa uma linha, com quantas
// vezes; reler as mesmas linhas não conta de novo; o evento do log junta as
// repetições pela mesma regra.

func aceiteDevLine(id uint64, at time.Time, topics, msg string) equipment.LogLine {
	return equipment.LogLine{ID: id, At: at, Topics: topics, Message: msg}
}

const aceiteDuplex = "ether1 excessive or late collision, link duplex mismatch?"

func aceiteDevLog(t *testing.T, j *journey, q equipment.LogQuery) ([]equipment.LogRow, int) {
	t.Helper()
	rows, total, c := j.st.ListDeviceLog(context.Background(), companyX, q)
	if c != equipment.OK {
		t.Fatal(c)
	}
	return rows, total
}

func TestAceiteLogGuardaAgrupaENaoContaDeNovo(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	lines := []equipment.LogLine{
		aceiteDevLine(1, t0, "interface,warning", aceiteDuplex),
		aceiteDevLine(2, t0.Add(10*time.Second), "system,info,account", "user tecnico logged in from 192.0.2.10 via winbox"),
		aceiteDevLine(3, t0.Add(30*time.Second), "interface,warning", aceiteDuplex),
		aceiteDevLine(4, t0.Add(time.Minute), "interface,warning", aceiteDuplex),
	}
	aceiteLogSave(t, j, target, lines...)
	aceiteLogSave(t, j, target, lines...)
	rows, total := aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID})
	if total != 2 || len(rows) != 2 {
		t.Fatalf("esperado 2 linhas (repetida agrupada), veio %d: %+v", total, rows)
	}
	d := rows[0]
	if d.Message != aceiteDuplex || d.Repeat != 3 || d.At != equipment.PPTime(t0) ||
		d.LastAt != equipment.PPTime(t0.Add(time.Minute)) || d.Category != "interface" || d.Severity != "warning" ||
		d.Event != "PORT_COLLISION" {
		t.Fatalf("linha agrupada errada (mais nova primeiro, 3 vezes, sem contar a releitura): %+v", d)
	}
	aceiteLogSave(t, j, target, aceiteDevLine(9, t0.Add(2*time.Hour), "interface,warning", aceiteDuplex))
	if _, total = aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID}); total != 3 {
		t.Fatalf("a mesma mensagem 2 h depois deve abrir outra linha: %d", total)
	}
	if rows, total = aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID, Category: "access"}); total != 1 ||
		rows[0].Event != "DEVICE_ACCESS" {
		t.Fatalf("filtro de categoria: %d %+v", total, rows)
	}
	if _, total = aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID, Problems: true}); total != 2 {
		t.Fatalf("só erros e avisos: %d", total)
	}
}

func TestAceiteLogViraEventoComContagem(t *testing.T) {
	j, target := ppStoreSetup(t)
	t0 := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Second)
	fail := "login failure for user erp from 192.0.2.250 via api"
	aceiteLogSave(t, j, target,
		aceiteDevLine(1, t0, "system,error,critical", fail),
		aceiteDevLine(2, t0.Add(5*time.Minute), "system,error,critical", fail),
		aceiteDevLine(3, t0.Add(10*time.Minute), "system,error,critical", fail),
		aceiteDevLine(4, t0.Add(11*time.Minute), "system,info", "ppp secret <cliente-0081> removed by script:erp_login_local/action:9"),
		aceiteDevLine(5, t0.Add(11*time.Minute), "system,info",
			"ppp secret <cliente-0082> added by script:erp_login_local (*8 = /ppp secret add)"),
		aceiteDevLine(6, t0.Add(12*time.Minute), "pppoe,ppp,info", "<pppoe-cliente-0007>: terminating... - peer is not responding"))
	ev, total, c := j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{DeviceID: target.Device.ID, Kind: "LOGIN_FAILURE"})
	if c != equipment.OK || total != 1 || ev[0].Count != 3 || ev[0].Subject != "erp via api" ||
		ev[0].Started != equipment.PPTime(t0) || ev[0].Ended != equipment.PPTime(t0.Add(10*time.Minute)) {
		t.Fatalf("falha de login deve ser 1 evento com 3 vezes, do primeiro ao último: %v %d %+v", c, total, ev)
	}
	ev, total, _ = j.st.ListEvents(context.Background(), companyX, equipment.EventQuery{DeviceID: target.Device.ID, Kind: "CONFIG_CHANGE"})
	if total != 1 || ev[0].Count != 2 || ev[0].Subject != "script:erp_login_local" ||
		!strings.Contains(ev[0].After, "added=1") || !strings.Contains(ev[0].After, "removed=1") {
		t.Fatalf("mudança de configuração do script: %d %+v", total, ev)
	}
	if n := aceiteEvCount(t, j, "SELECT COUNT(*) FROM device_events WHERE device_id=? AND kind='PPP_SESSION'",
		target.Device.ID); n != 0 {
		t.Fatalf("queda PPPoE já é evento pela sessão; não pode virar device_events: %d", n)
	}
}

func TestAceiteLogGuardado90Dias(t *testing.T) {
	j, target := ppStoreSetup(t)
	now := time.Now().UTC().Truncate(time.Second)
	aceiteLogSave(t, j, target,
		aceiteDevLine(1, now.Add(-91*24*time.Hour), "interface,warning", aceiteDuplex),
		aceiteDevLine(2, now.Add(-89*24*time.Hour), "dhcp,error", "pool6 refused acquire: bad preferred prefix! (1)"))
	r := pulse.Reading{Identity: target.Device.Identity, At: now, Uptime: time.Hour}
	if c := j.st.SavePulseReading(context.Background(), companyX, target, r); c != equipment.OK {
		t.Fatal(c)
	}
	rows, total := aceiteDevLog(t, j, equipment.LogQuery{DeviceID: target.Device.ID})
	if total != 1 || rows[0].Category != "dhcp" {
		t.Fatalf("linha de 91 dias deveria sair e a de 89 ficar: %d %+v", total, rows)
	}
}
