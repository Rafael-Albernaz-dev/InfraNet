package deviceparse

import (
	"testing"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-LOG Correção 2 (Claude, 20/11). Não editar.
// No RouterOS v6 a 1.ª leitura estoura o prazo no meio. O script anda do mais novo
// para o mais antigo, então o que chegou antes do corte são as linhas mais novas:
// guardar as linhas completas, avançar o cursor até a mais nova e marcar Limited.

const aceiteTruncClock = "C\t=nov/20/2026\t=17:29:29\t=4294956496\n"

func TestAceiteLogTruncadoGuardaAsMaisNovas(t *testing.T) {
	text := aceiteTruncClock +
		"L\t*3EA\t=17:29:20\t=system,info\t=user tecnico logged in from 192.0.2.10 via api\n" +
		"L\t*3E9\t=17:29:10\t=pppoe,ppp,info\t=<pppoe-cliente-0042>: terminating... - peer is not responding\n" +
		"L\t*3E8\t=17:29:00\t=interface,info\t=ether2 link up (speed 1G, full duplex)\n" +
		"L\t*3E7\t=17:28:5"
	log, code := ParseLiveLogTruncated(text)
	if code != equipment.OK {
		t.Fatalf("saída cortada com relógio e linhas completas deve servir: %v", code)
	}
	if len(log.Lines) != 3 || log.MaxID != 0x3EA || !log.Limited {
		t.Fatalf("esperado 3 linhas, cursor *3EA e Limited: %+v", log)
	}
	for _, l := range log.Lines {
		if l.ID == 0x3E7 {
			t.Fatal("a linha incompleta do corte não pode entrar")
		}
	}
}

func TestAceiteLogTruncadoSemRelogioNaoServe(t *testing.T) {
	text := "L\t*3EA\t=17:29:20\t=system,info\t=user tecnico logged in from 192.0.2.10 via api\n"
	if _, code := ParseLiveLogTruncated(text); code == equipment.OK {
		t.Fatal("sem a linha C do relógio a hora das linhas é incerta; não pode gravar")
	}
}

func TestAceiteLogTruncadoComRodapeIgualAoNormal(t *testing.T) {
	text := aceiteTruncClock +
		"L\t*3EA\t=17:29:20\t=system,info\t=user tecnico logged in from 192.0.2.10 via api\n" +
		"Z\t1\t*3EA\tfalse\n"
	got, code := ParseLiveLogTruncated(text)
	want, wantCode := ParseLiveLog(text)
	if code != equipment.OK || wantCode != equipment.OK {
		t.Fatalf("saída completa: truncado=%v normal=%v", code, wantCode)
	}
	if got.Limited || got.MaxID != want.MaxID || len(got.Lines) != len(want.Lines) {
		t.Fatalf("com rodapé, o resultado deve ser o do parser normal: %+v x %+v", got, want)
	}
}
