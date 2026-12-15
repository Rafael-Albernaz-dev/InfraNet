package pulse

import (
	"context"
	"sync"
	"testing"
	"time"
)

type fakeLocalNetwork struct {
	mu      sync.Mutex
	online  bool
	gateway string
}

func (f *fakeLocalNetwork) Online() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.online
}

func (f *fakeLocalNetwork) Gateway() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gateway
}

type capturePresence struct {
	mu    sync.Mutex
	snaps []Snapshot
}

func (p *capturePresence) LoadPresence(context.Context, string) (map[string]DeviceStatus, error) {
	return nil, nil
}

func (p *capturePresence) SavePresence(_ context.Context, _ string, snap Snapshot, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.snaps = append(p.snaps, snap)
	return nil
}

func runReasonCycle(c *Collector, base int) {
	for s := 0; s < Slots; s++ {
		c.Step(context.Background(), s, at(base+s))
	}
}

func TestCollectorSuppressesOfflineWhenServerLosesRoute(t *testing.T) {
	targets := aceiteEvTargets(true, "a", "b")
	prober := &mapProber{outcomes: map[string]Outcome{}}
	for _, target := range targets {
		prober.outcomes[target.Address] = Reply
	}
	local := &fakeLocalNetwork{online: true}
	store := &capturePresence{}
	c := NewCollector(&fakeInventory{profile: "p1", targets: targets, ok: true}, prober, 4)
	c.SetLocalNetwork(local)
	c.SetPresenceStore(store)
	runReasonCycle(c, 0)
	local.online = false
	prober.outcomes[targets[0].Address] = NoReply
	prober.outcomes[targets[1].Address] = NoReply
	for i := 10; i <= 30; i += 10 {
		runReasonCycle(c, i)
	}
	snap, ok := c.Snapshot("p1", at(39))
	if !ok || snap.Network != NoResponse || snap.Reason != ReasonLocalOffline || !snap.NetworkSince.Equal(at(10)) {
		t.Fatalf("snapshot = %+v, want no_response/local_offline from route loss", snap)
	}
	for _, target := range targets {
		if snap.Devices[target.ID].State != Unknown {
			t.Fatalf("route loss gave %s a device state: %+v", target.ID, snap)
		}
	}
	last := store.snaps[len(store.snaps)-1]
	if last.Network != NoResponse || last.Reason != ReasonLocalOffline || len(last.Bursts) != 0 {
		t.Fatalf("unexpected persisted network state: %+v", last)
	}
	local.online = true
	runReasonCycle(c, 40)
	snap, ok = c.Snapshot("p1", at(49))
	if !ok || snap.Network != NetworkOK || snap.Devices[targets[1].ID].State == Offline {
		t.Fatalf("route recovery must wait for three fresh failures: %+v", snap)
	}
}

func TestCollectorClassifiesLocalOfflineAndNoReply(t *testing.T) {
	targets := aceiteEvTargets(false, "a", "b")
	prober := &mapProber{outcomes: map[string]Outcome{
		targets[0].Address: Reply,
		targets[1].Address: Reply,
	}}
	local := &fakeLocalNetwork{online: true}
	c := NewCollector(&fakeInventory{profile: "p1", targets: targets, ok: true}, prober, 4)
	c.SetLocalNetwork(local)

	runReasonCycle(c, 0)
	prober.outcomes[targets[0].Address] = NoReply
	prober.outcomes[targets[1].Address] = NoReply
	runReasonCycle(c, 10)

	snap, ok := c.Snapshot("p1", at(19))
	if !ok || snap.Network != NoResponse || snap.Reason != ReasonNoReply {
		t.Fatalf("online PC snapshot = %+v, want no_response/no_reply", snap)
	}
	local.mu.Lock()
	local.online = false
	local.mu.Unlock()
	c.Step(context.Background(), 0, at(20))
	snap, ok = c.Snapshot("p1", at(20))
	if !ok || snap.Network != NoResponse || snap.Reason != ReasonLocalOffline {
		t.Fatalf("offline PC snapshot = %+v, want no_response/local_offline", snap)
	}
}

func TestGatewayLossAndRecoveryDoesNotChangeDevicePresence(t *testing.T) {
	c, prober, store, targets := newGatewayTestCollector(Reply)
	runReasonCycle(c, 0)
	prober.outcomes["192.0.2.254"] = NoReply
	for sec := 10; sec < 90; sec += 10 {
		runReasonCycle(c, sec)
		if !store.snaps[len(store.snaps)-1].GatewayDownSince.IsZero() {
			t.Fatalf("gateway marked down before three 30s misses at %d", sec)
		}
	}
	runReasonCycle(c, 90)
	last := store.snaps[len(store.snaps)-1]
	if last.Network != NetworkOK || !last.GatewayDownSince.Equal(at(90)) || last.Reason != "" || len(last.Bursts) != 0 {
		t.Fatalf("gateway loss must be informational: %+v", last)
	}
	for _, target := range targets {
		if last.Devices[target.ID].State != Online {
			t.Fatalf("gateway loss changed the equipment state: %+v", last)
		}
	}
	prober.outcomes["192.0.2.254"] = Reply
	runReasonCycle(c, 120)
	last = store.snaps[len(store.snaps)-1]
	if last.Network != NetworkOK || !last.GatewayDownSince.IsZero() {
		t.Fatalf("gateway recovery must close the interval: %+v", last)
	}
}

func TestGatewayThatNeverRespondedDoesNotOpenAnEvent(t *testing.T) {
	c, _, store, _ := newGatewayTestCollector(NoReply)
	for i := 0; i < 12; i++ {
		runReasonCycle(c, i*10)
	}
	for _, snap := range store.snaps {
		if snap.Network != NetworkOK || !snap.GatewayDownSince.IsZero() {
			t.Fatalf("no gateway event is expected before an initial reply: %+v", snap)
		}
	}
}

func newGatewayTestCollector(gateway Outcome) (*Collector, *mapProber, *capturePresence, []Target) {
	targets := aceiteEvTargets(false, "a", "b")
	prober := &mapProber{outcomes: map[string]Outcome{"192.0.2.254": gateway}}
	for _, target := range targets {
		prober.outcomes[target.Address] = Reply
	}
	store := &capturePresence{}
	c := NewCollector(&fakeInventory{profile: "p1", targets: targets, ok: true}, prober, 4)
	c.SetLocalNetwork(&fakeLocalNetwork{online: true, gateway: "192.0.2.254"})
	c.SetPresenceStore(store)
	return c, prober, store, targets
}

func TestGatewaySkipsEmptyInventoryAndResetsLossesOnReply(t *testing.T) {
	inv := &fakeInventory{profile: "p", ok: true}
	probe := &fakeProber{outcome: Reply}
	store := &capturePresence{}
	c := NewCollector(inv, probe, 2)
	c.SetLocalNetwork(&fakeLocalNetwork{gateway: "gateway"})
	c.SetPresenceStore(store)
	runReasonCycle(c, 0)
	if len(probe.calls) != 0 || len(store.snaps) != 0 {
		t.Fatalf("empty inventory: probes=%v snapshots=%d", probe.calls, len(store.snaps))
	}
	inv.set("p", []Target{a}, true)
	for sec := 10; sec <= 160; sec += 10 {
		probe.outcome = NoReply
		if sec == 10 || sec == 100 {
			probe.outcome = Reply
		}
		runReasonCycle(c, sec)
		if !store.snaps[len(store.snaps)-1].GatewayDownSince.IsZero() {
			t.Fatal("nonconsecutive misses opened an event")
		}
	}
	if n := probe.calls["gateway"]; n != 6 {
		t.Fatalf("gateway probes=%d, want 6", n)
	}
}

func TestTickerJitterDoesNotSkipPingOrReadSlots(t *testing.T) {
	inv := &fakeInventory{profile: "p", targets: []Target{a}, ok: true}
	probe := &fakeProber{outcome: Reply}
	c := NewCollector(inv, probe, 1)
	reader, dialer, _ := montar(1, alvo)
	defer reader.Close()
	for sec := range 180 {
		now := at(sec).Add(-time.Duration(sec) * time.Microsecond)
		c.Step(context.Background(), sec%Slots, now)
		reader.Step(context.Background(), sec%ReadSlots, now)
	}
	if n, m := probe.calls[a.Address], dialer.reads[alvo.ID]; n != 18 || m != 3 {
		t.Fatalf("180 ticks: got %d pings and %d reads, want 18 and 3", n, m)
	}
}
