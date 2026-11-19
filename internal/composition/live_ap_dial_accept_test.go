package composition

import (
	"context"
	"testing"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-AP-LEITURA (Claude, 19/11). Não editar.
// O AP v6 elegível pela família vira alvo, mas a discagem usa o alvo do storage,
// que não traz Result (storage/pppoe.go ppTarget), e recusa antes do cofre.
func TestAceiteAPv6SemPerfilDeRadioChegaAoCofre(t *testing.T) {
	d := equipment.Device{ID: "ap", Role: equipment.RoleAP, Active: true, Transport: equipment.TransportSSH,
		CredentialID: "c", Fingerprint: "trusted", Revision: 3,
		Result: &equipment.Observation{Family: equipment.RouterFamilyV6}}
	inv, store := liveTestInventory(d)
	real := d
	real.Result = nil // o que ppTarget devolve de verdade
	store.target = equipment.PPTarget{Company: "p", Device: real, Credential: store.credentials[0]}
	vault := &liveTestVault{}
	_, targets, _ := inv.ReadTargets(context.Background())
	if len(targets) != 1 {
		t.Fatal("AP v6 não virou alvo", targets)
	}
	// ignored: a prova olha só se o cofre foi aberto.
	_, _ = (liveDialer{inventory: inv, vault: vault}).Dial(context.Background(), targets[0])
	if vault.opens.Load() != 1 {
		t.Fatal("AP v6 é alvo da lista, mas a discagem recusa antes de abrir o cofre: ReadLost silencioso")
	}
}
