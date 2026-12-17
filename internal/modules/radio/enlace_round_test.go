package radio

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

type temporarilyUnavailableEnlaceStore struct {
	Store
	calls int
}

func (s *temporarilyUnavailableEnlaceStore) InterfaceAPs(context.Context, string) ([]equipment.InterfaceAPs, Code) {
	s.calls++
	return nil, Unavailable
}

func (*temporarilyUnavailableEnlaceStore) EnlaceSessions(context.Context, string) ([]equipment.EnlaceSession, Code) {
	return nil, Unavailable
}

func (*temporarilyUnavailableEnlaceStore) SetInterfaceAPs(context.Context, string, equipment.InterfaceAPs) Code {
	panic("unexpected mutation")
}

func (*temporarilyUnavailableEnlaceStore) EquipmentModSeq(string) uint64     { return 1 }
func (*temporarilyUnavailableEnlaceStore) PPPoESessionsModSeq(string) uint64 { return 1 }

func TestEnlaceRetriesTransientStoreFailureOnNextTick(t *testing.T) {
	store := &temporarilyUnavailableEnlaceStore{}
	now := time.Now()
	s := NewWithInventory(radioLiveAuth{}, store, radioLiveVault{}, nil, radioLiveIDs{}, func() time.Time { return now })
	t.Cleanup(s.Close)
	profile := func() (string, bool) { return "synthetic", true }
	var idle enlaceIdleState
	s.runEnlaceTick(t.Context(), "synthetic", profile, &idle)
	now = now.Add(5 * time.Second)
	s.runEnlaceTick(t.Context(), "synthetic", profile, &idle)
	if store.calls != 2 {
		t.Fatalf("store was read %d times across two ticks after failure", store.calls)
	}
}

func TestAntennaChangeInvalidatesManualLinkAndAdoptsExistingAddress(t *testing.T) {
	row := PPRow{Login: "new", State: "ONLINE", Address: "192.0.2.10", Caller: "02:00:00:00:00:02"}
	old := RadioLink{Login: row.Login, Origin: "manual", MAC: "02:00:00:00:00:01"}
	view := equipment.EnlaceView{Link: &old, State: "ready"}
	applyEnlaceAssociation(&view, []RadioLink{old}, row, &State{})
	if view.Link != nil || view.Reason != string(equipment.RadioCodeAntennaChanged) || CurrentEnlaceAssociation(old, row, nil) {
		t.Fatal("old antenna still presented as current", view)
	}
	d := Device{ID: "target", Role: RoleCPE, Active: true, Address: row.Address, CPELogin: &equipment.CPELogin{Login: "old"}}
	if id, code := adoptEnlaceCPE([]Device{d}, row); code != OK || id != d.ID {
		t.Fatal("existing CPE not selected", code)
	}
	// ignored: a refusal has no candidate.
	if _, code := adoptEnlaceCPE([]Device{d, d}, row); code != RadioCodeLinkUnconfirmed {
		t.Fatal("ambiguous IP", code)
	}
}
