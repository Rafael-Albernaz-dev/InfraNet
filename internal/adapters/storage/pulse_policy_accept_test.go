package storage

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-A1 (Claude, 13/12/2026). Política de pulso por equipamento → grupo (o mais próximo
// na árvore) → padrão 10 s / 3 perdas / 60 s. Campo zero herda. Piso inicial = padrão atual:
// mais rápido que o padrão é recusado até medir capacidade (docs/decisions/PROPOSTA-L-A1-A2-A3.md §1).
// Vermelho até existirem equipment.PulsePolicy, Store.SetPulsePolicy e Store.EffectivePulsePolicy.

func aceiteA1Groups(t *testing.T, j *journey, deviceID string) (parent, child string) {
	t.Helper()
	parent, child = uuid.NewString(), uuid.NewString()
	if c := j.st.UpdateEquipment(context.Background(), companyX, func(st *equipment.State) equipment.Code {
		st.Groups = append(st.Groups, equipment.Group{ID: parent, Name: "Torre aceite"},
			equipment.Group{ID: child, Parent: parent, Name: "Setor aceite"})
		for i := range st.Devices {
			if st.Devices[i].ID == deviceID {
				st.Devices[i].GroupID = child
			}
		}
		return equipment.OK
	}); c != equipment.OK {
		t.Fatal(c)
	}
	return parent, child
}

func aceiteA1Effective(t *testing.T, j *journey, deviceID string) equipment.PulsePolicy {
	t.Helper()
	p, c := j.st.EffectivePulsePolicy(context.Background(), companyX, deviceID)
	if c != equipment.OK {
		t.Fatalf("EffectivePulsePolicy: %s", c)
	}
	return p
}

func aceiteA1Set(t *testing.T, j *journey, target equipment.PulsePolicyTarget, p equipment.PulsePolicy) equipment.Code {
	t.Helper()
	return j.st.SetPulsePolicy(context.Background(), companyX, target, p)
}

// Sem nada configurado, vale o comportamento de hoje.
func TestAceiteA1DefaultIsTodaysBehaviour(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	got := aceiteA1Effective(t, j, target.Device.ID)
	want := equipment.PulsePolicy{PingSeconds: 10, LossesToOffline: 3, ReadSeconds: 60}
	if got != want {
		t.Fatalf("default policy = %+v, want %+v", got, want)
	}
}

// O grupo pai vale para o filho; o equipamento sobrepõe só o campo que definiu.
func TestAceiteA1DeviceOverridesNearestGroupFieldByField(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	parent, _ := aceiteA1Groups(t, j, target.Device.ID)
	if c := aceiteA1Set(t, j, equipment.PulsePolicyTarget{GroupID: parent},
		equipment.PulsePolicy{PingSeconds: 20, LossesToOffline: 5, ReadSeconds: 120}); c != equipment.OK {
		t.Fatalf("group policy: %s", c)
	}
	group := equipment.PulsePolicy{PingSeconds: 20, LossesToOffline: 5, ReadSeconds: 120}
	if got := aceiteA1Effective(t, j, target.Device.ID); got != group {
		t.Fatalf("inherited from parent group = %+v", got)
	}
	if c := aceiteA1Set(t, j, equipment.PulsePolicyTarget{DeviceID: target.Device.ID},
		equipment.PulsePolicy{PingSeconds: 30}); c != equipment.OK {
		t.Fatalf("device policy: %s", c)
	}
	mixed := equipment.PulsePolicy{PingSeconds: 30, LossesToOffline: 5, ReadSeconds: 120}
	if got := aceiteA1Effective(t, j, target.Device.ID); got != mixed {
		t.Fatalf("device override field by field = %+v", got)
	}
}

// Piso inicial: mais rápido que o padrão é recusado e nada é gravado.
func TestAceiteA1FasterThanFloorIsRejected(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	dev := equipment.PulsePolicyTarget{DeviceID: target.Device.ID}
	for _, p := range []equipment.PulsePolicy{{PingSeconds: 5}, {ReadSeconds: 30}, {LossesToOffline: 1}} {
		if c := aceiteA1Set(t, j, dev, p); c != equipment.Invalid {
			t.Fatalf("policy %+v accepted with %s", p, c)
		}
	}
	floor := equipment.PulsePolicy{PingSeconds: 10, LossesToOffline: 3, ReadSeconds: 60}
	if got := aceiteA1Effective(t, j, target.Device.ID); got != floor {
		t.Fatalf("rejected policy changed effective = %+v", got)
	}
}
