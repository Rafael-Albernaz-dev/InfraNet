package composition

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/pulse"
)

type seqPulseStore struct {
	*pulseStore
	seq   atomic.Uint64
	creds []equipment.SealedCredential
}

func (s *seqPulseStore) EquipmentModSeq(string) uint64 { return s.seq.Load() }

func (s *seqPulseStore) ReadEquipment(context.Context, string) (equipment.State, equipment.Code) {
	s.reads.Add(1)
	return equipment.State{Devices: s.devices, Credentials: s.creds}, equipment.OK
}

type noopIDs struct{}

func (noopIDs) ID() (string, equipment.Code) {
	return "00000000-0000-4000-8000-000000000001", equipment.OK
}

type staticProber struct{}

func (staticProber) Probe(context.Context, string) pulse.Outcome {
	return pulse.Outcome("")
}

func TestCachedPulseInventoryReloadsWhenEquipmentModSeqAdvances(t *testing.T) {
	base := &pulseStore{
		state:   access.State{Account: &access.Account{Profile: "p"}, Companies: []access.Company{{ID: "p"}}},
		devices: []equipment.Device{{ID: "d1", Active: true, Address: "192.0.2.1"}},
	}
	store := &seqPulseStore{pulseStore: base}
	store.seq.Store(1)
	auth := access.New(store, nil, time.Now, 1000, "a")
	inv := &cachedPulseInventory{base: pulseInventory{access: auth, store: store}}

	_, targets, ok := inv.Targets(context.Background())
	if !ok || len(targets) != 1 || store.reads.Load() != 1 {
		t.Fatalf("first read: ok=%v len=%d reads=%d", ok, len(targets), store.reads.Load())
	}
	_, targets, ok = inv.Targets(context.Background())
	if !ok || len(targets) != 1 || store.reads.Load() != 1 {
		t.Fatalf("cached read: ok=%v len=%d reads=%d", ok, len(targets), store.reads.Load())
	}
	store.devices = append(store.devices, equipment.Device{ID: "d2", Active: true, Address: "192.0.2.2"})
	store.seq.Store(2)
	_, targets, ok = inv.Targets(context.Background())
	if !ok || len(targets) != 2 || store.reads.Load() != 2 {
		t.Fatalf("reloaded read: ok=%v len=%d reads=%d", ok, len(targets), store.reads.Load())
	}
}

func TestFirstContactCacheWakesAtExactNextDueTime(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	base := &pulseStore{
		state: access.State{Account: &access.Account{Profile: "p"}, Companies: []access.Company{{ID: "p"}}},
		devices: []equipment.Device{{
			ID: "d1", Active: true, Address: "192.0.2.1", Revision: 1, CredentialID: "c1",
			LastAttempt: &equipment.Attempt{
				At: equipment.PPTime(now.Add(-9 * time.Minute)), Code: equipment.RadioCodeConnectFailed,
				DeviceRevision: 1, CredentialRevision: 1,
			},
		}},
	}
	store := &seqPulseStore{
		pulseStore: base,
		creds:      []equipment.SealedCredential{{Metadata: equipment.Credential{ID: "c1", Revision: 1}}},
	}
	store.seq.Store(1)
	auth := access.New(store, nil, func() time.Time { return now }, 1000, "a")
	inv := inventory.New(auth, store, nil, nil, noopIDs{}, func() time.Time { return now })
	defer inv.Close()
	ping := pulse.NewCollector(pulseInventory{access: auth, store: store}, staticProber{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go ping.Run(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := ping.Snapshot("p", time.Now()); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	slots := make(chan struct{}, 1)
	var cache firstContactCache
	before := store.reads.Load()
	cache.runRound(ctx, auth, inv, ping, now, slots)
	afterFirst := store.reads.Load()
	if afterFirst <= before || !cache.ready || !cache.hasNext || !cache.nextCheck.Equal(now.Add(time.Minute)) {
		t.Fatalf("expected nextCheck=+1m, got ready=%v hasNext=%v next=%v", cache.ready, cache.hasNext, cache.nextCheck)
	}
	// 30s later: still before +1m -> skipped (no ReadEquipment).
	cache.runRound(ctx, auth, inv, ping, now.Add(30*time.Second), slots)
	if store.reads.Load() != afterFirst {
		t.Fatalf("expected cache skip before due time, reads=%d->%d", afterFirst, store.reads.Load())
	}
	// At exact +1m: wakes immediately (no extra 30s delay).
	cache.runRound(ctx, auth, inv, ping, now.Add(time.Minute), slots)
	if store.reads.Load() <= afterFirst {
		t.Fatalf("expected wake at exact next due time, reads stayed %d", store.reads.Load())
	}
}
