package pulse

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeLocalNetwork struct {
	mu     sync.Mutex
	online bool
	routes map[string]string
	up     map[string]bool
}

func (f *fakeLocalNetwork) Online() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.online
}

func (f *fakeLocalNetwork) RouteInterface(addr string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.routes[addr]
}

func (f *fakeLocalNetwork) InterfaceUp(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.up[name]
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

func TestCollectorClassifiesVPNDownAndEdgeSilentByEdgeInterface(t *testing.T) {
	var buf strings.Builder
	report := func(format string, args ...any) { buf.WriteString(fmt.Sprintf(format, args...) + "\n") }

	targets := aceiteEvTargets(true, "a", "f")
	prober := &mapProber{outcomes: map[string]Outcome{
		targets[0].Address: Reply,
		targets[1].Address: Reply,
		targets[2].Address: Reply,
	}}
	local := &fakeLocalNetwork{
		online: true,
		routes: map[string]string{targets[0].Address: "ppp0"},
		up:     map[string]bool{"ppp0": true},
	}
	store := &capturePresence{}
	c := NewCollector(&fakeInventory{profile: "p1", targets: targets, ok: true}, prober, 4)
	c.SetReporter(report)
	c.SetLocalNetwork(local)
	c.SetPresenceStore(store)

	runReasonCycle(c, 0)
	prober.outcomes[targets[0].Address] = NoReply
	prober.outcomes[targets[1].Address] = NoReply
	local.mu.Lock()
	local.up["ppp0"] = false
	local.mu.Unlock()
	runReasonCycle(c, 10)
	runReasonCycle(c, 20)
	runReasonCycle(c, 30)

	snap, ok := c.Snapshot("p1", at(39))
	if !ok || snap.Network != EdgeUnreachable || snap.Reason != ReasonVPNDown || snap.ReasonInterface != "ppp0" {
		t.Fatalf("vpn down snapshot = %+v, want no_edge/vpn_down/ppp0", snap)
	}
	if !strings.Contains(buf.String(), "pulse network event=start kind=NO_EDGE_ACCESS reason=vpn_down iface=ppp0") {
		t.Fatalf("journal missing vpn_down reason/iface:\n%s", buf.String())
	}
	lastSaved := store.snaps[len(store.snaps)-1]
	if lastSaved.Reason != ReasonVPNDown || lastSaved.ReasonInterface != "ppp0" {
		t.Fatalf("saved snapshot reason = %q/%q, want vpn_down/ppp0", lastSaved.Reason, lastSaved.ReasonInterface)
	}

	local.mu.Lock()
	local.up["ppp0"] = true
	local.mu.Unlock()
	snap, ok = c.Snapshot("p1", at(40))
	if !ok || snap.Network != EdgeUnreachable || snap.Reason != ReasonEdgeSilent || snap.ReasonInterface != "" {
		t.Fatalf("edge silent snapshot = %+v, want no_edge/edge_silent/empty", snap)
	}
}

func TestCollectorReportsVPNDownWhenAllTargetsStopReplying(t *testing.T) {
	targets := aceiteEvTargets(true, "a")
	prober := &mapProber{outcomes: map[string]Outcome{}}
	local := &fakeLocalNetwork{online: true, routes: map[string]string{targets[0].Address: "ppp0"}, up: map[string]bool{"ppp0": true}}
	for _, target := range targets {
		prober.outcomes[target.Address] = Reply
	}
	c := NewCollector(&fakeInventory{profile: "p1", targets: targets, ok: true}, prober, 4)
	c.SetLocalNetwork(local)
	runReasonCycle(c, 0)
	local.up["ppp0"] = false
	for _, target := range targets {
		prober.outcomes[target.Address] = NoReply
	}
	runReasonCycle(c, 10)
	snap, ok := c.Snapshot("p1", at(19))
	if !ok || snap.Network != NoResponse || snap.Reason != ReasonVPNDown || snap.ReasonInterface != "ppp0" {
		t.Fatalf("snapshot = %+v, want no_response/vpn_down/ppp0", snap)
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
	snap, ok = c.Snapshot("p1", at(20))
	if !ok || snap.Network != NoResponse || snap.Reason != ReasonLocalOffline {
		t.Fatalf("offline PC snapshot = %+v, want no_response/local_offline", snap)
	}
}
