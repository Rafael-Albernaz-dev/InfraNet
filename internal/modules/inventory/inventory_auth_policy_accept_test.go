package inventory

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-SSH-COMPAT (Claude, 20/11). Não editar.
// Antes desta slice, o app só tentava login por senha simples. Um equipamento
// que só aceita keyboard-interactive saiu como "senha recusada" e ficou travado
// até trocar a credencial. A recusa antiga é refeita uma vez; a nova continua travando.

func TestAceiteRecusaAntigaTentaDeNovoUmaVez(t *testing.T) {
	now := time.Date(2026, 11, 20, 20, 0, 0, 0, time.UTC)
	d := Device{Active: true, CredentialID: "c1", Revision: 3, LastAttempt: &Attempt{
		Code: equipment.RadioCodeRemoteAuthFailed, CredentialRevision: 7, DeviceRevision: 3,
		At: PPTime(now.Add(-time.Minute)),
	}}
	if !BasicContactDue(d, 7, now) {
		t.Fatal("recusa registrada antes da política nova deve ser refeita")
	}
	d.LastAttempt.AuthPolicy = SSHAuthPolicy
	if BasicContactDue(d, 7, now) {
		t.Fatal("recusa com a política atual continua travada até trocar a credencial")
	}
}
