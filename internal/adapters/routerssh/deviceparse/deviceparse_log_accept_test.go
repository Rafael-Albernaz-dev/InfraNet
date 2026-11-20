package deviceparse

import (
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-EVENTOS-B (Claude, 19/11). Não editar.
// O concentrador entrega, a cada leitura de 1 min, só as linhas novas de queda de
// PPPoE e de link de porta, com o relógio dele para converter a hora.

func TestAceiteLogComandoSoLeituraComCursor(t *testing.T) {
	cmd := LogCommand(6699)
	for _, want := range []string{"/log find", "terminating", "link", "/system clock get", "6699"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("comando do log sem %q", want)
		}
	}
	for _, forbidden := range []string{" print", " set ", " add ", " remove ", "password", "follow"} {
		if strings.Contains(cmd, forbidden) {
			t.Fatalf("comando do log contém %q", forbidden)
		}
	}
	if LogCommand(1) == LogCommand(2) {
		t.Fatal("o cursor não entra no comando")
	}
}

func aceiteLogParse(t *testing.T, text string) equipment.DeviceLog {
	t.Helper()
	log, code := ParseLiveLog(text)
	if code != equipment.OK {
		t.Fatalf("parse: %v", code)
	}
	return log
}

func aceiteLogAt(t *testing.T, log equipment.DeviceLog, i int, want string) {
	t.Helper()
	exp, err := time.Parse(time.RFC3339, want)
	if err != nil {
		t.Fatal(err)
	}
	if i >= len(log.Lines) {
		t.Fatalf("linha %d não veio (%d linhas)", i, len(log.Lines))
	}
	if !log.Lines[i].At.Equal(exp) {
		t.Fatalf("linha %d: hora %v, esperado %s", i, log.Lines[i].At, want)
	}
}

// RouterOS 7 escreve "MM-DD HH:MM:SS" para dias anteriores e só "HH:MM:SS" para
// hoje; o relógio do roteador está em UTC−3. A hora gravada é UTC.
func TestAceiteLogHoraDoRouterOS7(t *testing.T) {
	text := "C\t=2026-11-19\t=18:21:04\t=-10800\n" +
		"L\t*1A2B\t=11-18 12:06:23\t=pppoe,ppp,info\t=<pppoe-cliente-0001>: terminating... - peer is not responding\n" +
		"L\t*1A2C\t=06:00:41\t=interface,info\t=ether7 link down\n" +
		"L\t*1A2D\t=2026-11-19 07:00:00\t=interface,info\t=ether7 link up (speed 100M, full duplex)\n" +
		"Z\t3\t*1A2D\tfalse\n"
	log := aceiteLogParse(t, text)
	if len(log.Lines) != 3 || log.MaxID != 0x1A2D || log.Limited {
		t.Fatalf("linhas %d, cursor %x, limitado %v", len(log.Lines), log.MaxID, log.Limited)
	}
	aceiteLogAt(t, log, 0, "2026-11-18T15:06:23Z")
	aceiteLogAt(t, log, 1, "2026-11-19T09:00:41Z")
	aceiteLogAt(t, log, 2, "2026-11-19T10:00:00Z")
	if log.Lines[0].ID != 0x1A2B || log.Lines[0].Topics != "pppoe,ppp,info" ||
		log.Lines[0].Message != "<pppoe-cliente-0001>: terminating... - peer is not responding" {
		t.Fatalf("linha 0: %+v", log.Lines[0])
	}
}

// RouterOS 6 escreve "mmm/dd HH:MM:SS", com espaço no fim da mensagem, e o
// gmt-offset pode vir como inteiro sem sinal. Na virada do ano, dezembro é do ano anterior.
func TestAceiteLogHoraDoRouterOS6EViradaDoAno(t *testing.T) {
	v6 := "C\t=nov/19/2026\t=18:21:17\t=4294956496\n" +
		"L\t*5\t=nov/17 22:43:46\t=pppoe,ppp,info\t=<pppoe-cliente-0002>: terminating... - disconnected \n" +
		"Z\t1\t*5\ttrue\n"
	log := aceiteLogParse(t, v6)
	aceiteLogAt(t, log, 0, "2026-11-18T01:43:46Z")
	if !log.Limited || log.Lines[0].Message != "<pppoe-cliente-0002>: terminating... - disconnected" {
		t.Fatalf("v6: %+v", log)
	}
	year := "C\t=jan/01/2027\t=00:05:00\t=-10800\n" +
		"L\t*9\t=dec/31 23:59:00\t=interface,info\t=ether1 link down\nZ\t1\t*9\tfalse\n"
	aceiteLogAt(t, aceiteLogParse(t, year), 0, "2027-01-01T02:59:00Z")
}

func TestAceiteLogSemRelogioNaoInventaHora(t *testing.T) {
	text := "L\t*1\t=06:00:41\t=interface,info\t=ether7 link down\nZ\t1\t*1\tfalse\n"
	if _, code := ParseLiveLog(text); code == equipment.OK {
		t.Fatal("sem o relógio do roteador a hora seria inventada")
	}
}
