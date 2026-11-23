package inventory

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-CPE-D, D3 revista (Claude, 22/11). Não editar. Copiar para internal/modules/inventory/.
// Senha recusada nunca é repetida sozinha: espera a credencial ou o equipamento mudar de revisão.
// Sem resposta continua com nova tentativa a cada 10 min.

var aceiteSenhaT0 = time.Date(2026, 11, 22, 20, 0, 0, 0, time.UTC)

func aceiteSenhaCPE(code equipment.Code) Device {
	return Device{ID: "cpe-1", Active: true, Role: equipment.RoleCPE, CredentialID: "cred-1", Revision: 3,
		CPELogin: &equipment.CPELogin{Login: "cliente-0001"},
		LastAttempt: &Attempt{Code: code, At: aceiteSenhaT0.Format(time.RFC3339Nano),
			CredentialRevision: 5, DeviceRevision: 3, AuthPolicy: SSHAuthPolicy}}
}

func TestAceiteSenhaRecusadaNaoRepeteComAMesmaCredencial(t *testing.T) {
	d := aceiteSenhaCPE(equipment.RadioCodeRemoteAuthFailed)
	for _, depois := range []time.Duration{11 * time.Minute, time.Hour, 24 * time.Hour} {
		if BasicContactDue(d, 5, aceiteSenhaT0.Add(depois)) {
			t.Fatalf("senha recusada não pode ser tentada de novo sozinha depois de %s", depois)
		}
	}
}

func TestAceiteSenhaRecusadaVoltaQuandoACredencialMuda(t *testing.T) {
	d := aceiteSenhaCPE(equipment.RadioCodeRemoteAuthFailed)
	if !BasicContactDue(d, 6, aceiteSenhaT0.Add(time.Minute)) {
		t.Fatal("credencial editada (nova revisão) libera uma tentativa")
	}
}

func TestAceiteSenhaRecusadaVoltaQuandoOEquipamentoMuda(t *testing.T) {
	d := aceiteSenhaCPE(equipment.RadioCodeRemoteAuthFailed)
	d.Revision = 4
	if !BasicContactDue(d, 5, aceiteSenhaT0.Add(time.Minute)) {
		t.Fatal("equipamento editado (nova revisão) libera uma tentativa")
	}
}

func TestAceiteSemRespostaSegueACada10Min(t *testing.T) {
	d := aceiteSenhaCPE(equipment.RadioCodeCPEUnreachable)
	if BasicContactDue(d, 5, aceiteSenhaT0.Add(5*time.Minute)) {
		t.Fatal("sem resposta espera 10 min")
	}
	if !BasicContactDue(d, 5, aceiteSenhaT0.Add(11*time.Minute)) {
		t.Fatal("sem resposta tenta de novo depois de 10 min")
	}
}
