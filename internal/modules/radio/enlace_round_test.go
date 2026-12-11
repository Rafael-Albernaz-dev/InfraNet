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
