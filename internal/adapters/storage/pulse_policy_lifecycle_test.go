package storage

import (
	"context"
	"testing"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

func TestPulsePolicyFollowsGroupMovesAndCascadesOnDeletion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	j, device := ppStoreSetup(t)
	parent, child := aceiteA1Groups(t, j, device.Device.ID)
	for _, tg := range []struct {
		target equipment.PulsePolicyTarget
		policy equipment.PulsePolicy
	}{
		{equipment.PulsePolicyTarget{GroupID: parent}, equipment.PulsePolicy{PingSeconds: 20, ReadSeconds: 120}},
		{equipment.PulsePolicyTarget{GroupID: child}, equipment.PulsePolicy{PingSeconds: 30}},
		{equipment.PulsePolicyTarget{DeviceID: device.Device.ID}, equipment.PulsePolicy{LossesToOffline: 5}},
	} {
		if code := j.st.SetPulsePolicy(ctx, companyX, tg.target, tg.policy); code != equipment.OK {
			t.Fatal(code)
		}
	}
	if got := aceiteA1Effective(t, j, device.Device.ID); got.PingSeconds != 30 || got.ReadSeconds != 120 || got.LossesToOffline != 5 {
		t.Fatalf("incorrect inheritance from child and parent: %+v", got)
	}
	if code := j.st.UpdateEquipment(ctx, companyX, func(st *equipment.State) equipment.Code {
		inventory.DeviceByID(st, device.Device.ID).GroupID = parent
		st.Groups = st.Groups[:len(st.Groups)-1]
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	if got := aceiteA1Effective(t, j, device.Device.ID); got.PingSeconds != 20 || got.ReadSeconds != 120 || got.LossesToOffline != 5 {
		t.Fatalf("incorrect inheritance after move and deletion: %+v", got)
	}
	if code := j.st.UpdateEquipment(ctx, companyX, func(st *equipment.State) equipment.Code {
		st.Devices = nil
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	var count int
	if err := j.st.unit.QueryRow("SELECT count(*) FROM pulse_policies").Scan(&count); err != nil || count != 1 {
		t.Fatalf("policy cascade: count=%d err=%v, want only the parent policy", count, err)
	}
}
