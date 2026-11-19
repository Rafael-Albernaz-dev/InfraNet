package inventory

import (
	"context"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"testing"
	"time"
)

type detailPulseAuth struct{}

func (detailPulseAuth) WithAuthorization(_ context.Context, _ uint32, _ access.Command, fn func(uint64) Code) Code {
	return fn(1)
}

type detailPulseStore struct{ state State }

func (s detailPulseStore) ReadEquipment(context.Context, string) (State, Code) { return s.state, OK }
func (detailPulseStore) UpdateEquipment(context.Context, string, func(*State) Code) Code {
	return OK
}

type detailPulseVault struct{ equipment.Vault }

func (detailPulseVault) Available() bool                   { return true }
func (detailPulseVault) Ready(string, string, []byte) bool { return true }

func TestConcentratorAndAPSheetReceiveCollectorPulse(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	concID := "00000000-0000-4000-8000-000000000010"
	apID := "00000000-0000-4000-8000-000000000020"
	devices := []Device{
		{ID: concID, Name: "Conc", Address: "198.51.100.7", Role: equipment.RoleConcentrator, Active: true},
		{ID: apID, Name: "AP", Address: "198.51.100.8", Role: equipment.RoleAP, Active: true},
	}
	svc := &Service{
		Auth:  detailPulseAuth{},
		Store: detailPulseStore{state: State{Devices: devices}},
		Vault: detailPulseVault{},
		Now:   func() time.Time { return now },
		Pulse: fixedPulse{pulse.Snapshot{
			Network: pulse.NetworkOK,
			Devices: map[string]pulse.DeviceStatus{
				concID: {Address: "198.51.100.7", State: pulse.Online, CheckedAt: now, LastReply: now},
				apID:   {Address: "198.51.100.8", State: pulse.Offline, CheckedAt: now},
			},
		}},
	}
	for _, tc := range []struct {
		id, want string
	}{
		{concID, string(pulse.Online)},
		{apID, string(pulse.Offline)},
	} {
		scope := access.Command{Profile: "p", ExpectedProfile: "p", Activation: "a", ExpectedActivation: "a"}
		view, code := svc.Handle(context.Background(), Command{Op: "inventory.get", ID: tc.id, Scope: scope})
		if code != OK || view.Device == nil {
			t.Fatalf("get %s failed: %s", tc.id, code)
		}
		if view.Device.Pulse == nil || view.Device.Pulse.State != tc.want {
			t.Fatalf("device %s pulse=%#v, want %s", tc.id, view.Device.Pulse, tc.want)
		}
	}
}
