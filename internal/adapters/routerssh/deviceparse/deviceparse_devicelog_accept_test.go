package deviceparse

import (
	"strings"
	"testing"
)

// Aceite L-LOG (Claude, 19/11). Não editar.
// A leitura de 1 min do concentrador e do AP traz todas as linhas novas do log,
// menos as de depuração, pelo mesmo formato C/L/Z da L-EVENTOS-B.

func TestAceiteLogCompletoSoLeituraComCursor(t *testing.T) {
	cmd := DeviceLogCommand(4242)
	for _, want := range []string{"/log find", "debug", "/system clock get", "4242"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("comando do log completo sem %q", want)
		}
	}
	for _, forbidden := range []string{"terminating", " print", " set ", " add ", " remove ", "password", "follow"} {
		if strings.Contains(cmd, forbidden) {
			t.Fatalf("comando do log completo contém %q", forbidden)
		}
	}
	if DeviceLogCommand(1) == DeviceLogCommand(2) || DeviceLogCommand(7) == LogCommand(7) {
		t.Fatal("o cursor não entra no comando, ou o comando completo ficou igual ao filtrado")
	}
}

func TestAceiteLogCompletoUsaOMesmoParser(t *testing.T) {
	text := "C\t=nov/19/2026\t=10:36:39\t=4294956496\n" +
		"L\t*3E7\t=nov/18 10:36:18\t=interface,warning\t=ether1 excessive or late collision, link duplex mismatch? \n" +
		"L\t*3E8\t=10:36:39\t=system,info,account\t=user tecnico logged in from 192.0.2.10 via api\n" +
		"Z\t2\t*3E8\tfalse\n"
	log := aceiteLogParse(t, text)
	if len(log.Lines) != 2 || log.MaxID != 0x3E8 || log.Lines[0].Message != "ether1 excessive or late collision, link duplex mismatch?" {
		t.Fatalf("log completo mal lido: %+v", log)
	}
	aceiteLogAt(t, log, 1, "2026-11-19T13:36:39Z")
}
