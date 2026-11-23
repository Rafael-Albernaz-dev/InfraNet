package pulse

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestNeverReplyingEdgePreservesDeviceOfflineDetection(t *testing.T) {
	tr := NewTracker()
	edge := Target{ID: "edge", Address: "192.0.2.1", Edge: true}
	a := Target{ID: "a", Address: "192.0.2.10"}
	c := Target{ID: "c", Address: "192.0.2.11"}
	tr.Sync([]Target{edge, a, c})
	tr.Record(a, Reply, at(0))
	for i := 1; i <= 3; i++ {
		tr.Record(edge, NoReply, at(i*10))
		tr.Record(a, NoReply, at(i*10))
		tr.Record(c, Reply, at(i*10+1))
	}
	snap := tr.Snapshot(at(32))
	if snap.Network != NetworkOK || snap.Devices["a"].State != Offline {
		t.Fatalf("network = %q, a = %q; want %q and %q", snap.Network, snap.Devices["a"].State, NetworkOK, Offline)
	}
}

func TestEdgeRecoveryRequiresNewFailureBeforeOffline(t *testing.T) {
	tr := NewTracker()
	edge := Target{ID: "edge", Address: "192.0.2.1", Edge: true}
	dev := Target{ID: "dev", Address: "192.0.2.10"}
	other := Target{ID: "other", Address: "192.0.2.11"}
	tr.Sync([]Target{edge, dev, other})
	tr.Record(edge, Reply, at(0))
	tr.Record(dev, Reply, at(0))
	tr.Record(other, Reply, at(0))
	for i := 1; i <= 3; i++ {
		tr.Record(edge, NoReply, at(i*10))
		tr.Record(dev, NoReply, at(i*10))
		tr.Record(other, Reply, at(i*10))
	}
	if snap := tr.Snapshot(at(35)); snap.Network != EdgeUnreachable || snap.Devices["dev"].State != Unknown {
		t.Fatalf("unexpected edge-down snapshot: %+v", snap)
	}
	tr.Record(edge, Reply, at(40))
	snap := tr.Snapshot(at(41))
	if snap.Network != NetworkOK || snap.Devices["dev"].State != Unknown {
		t.Fatalf("device must stay Unknown on edge return before new probes: %+v", snap)
	}
	for i := 0; i < 2; i++ {
		tr.Record(dev, NoReply, at(50+i*10))
		tr.Record(edge, Reply, at(51+i*10))
		if got := tr.Snapshot(at(52 + i*10)).Devices["dev"].State; got != Unknown {
			t.Fatalf("state after %d new failures = %q, want Unknown", i+1, got)
		}
	}
	tr.Record(dev, NoReply, at(70))
	if got := tr.Snapshot(at(71)).Devices["dev"].State; got != Offline {
		t.Fatalf("state after three new failures = %q, want OFFLINE", got)
	}
}

func TestBurstRemainsOpenUntilNoMemberIsOffline(t *testing.T) {
	tr, ts := aceiteEvTracker(aceiteEvTargets(true, "a", "b", "c", "f"))
	aceiteEvRun(tr, ts, map[string]int{"a": 10, "b": 20, "c": 30}, 70)
	if snap := tr.Snapshot(aceiteEvAt(71)); len(snap.Bursts) != 1 {
		t.Fatalf("expected 1 burst, got %+v", snap.Bursts)
	}
	tr.Record(ts["a"], Reply, aceiteEvAt(80))
	tr.Record(ts["b"], Reply, aceiteEvAt(80))
	if snap := tr.Snapshot(aceiteEvAt(81)); len(snap.Bursts) != 1 {
		t.Fatalf("burst closed while member c is still OFFLINE: %+v", snap.Bursts)
	}
	tr.Record(ts["c"], Reply, aceiteEvAt(90))
	if snap := tr.Snapshot(aceiteEvAt(91)); len(snap.Bursts) != 0 {
		t.Fatalf("burst stayed open after all members recovered: %+v", snap.Bursts)
	}
}

type mapProber struct{ outcomes map[string]Outcome }

func (p *mapProber) Probe(_ context.Context, addr string) Outcome { return p.outcomes[addr] }

type journalReadSession struct{ fault ReadFault }

func (s journalReadSession) Read(context.Context, ReadTarget) (Reading, ReadFault) {
	return Reading{Identity: "secret-login-never-logged"}, s.fault
}
func (s journalReadSession) Close() {}

type journalReadDialer struct{ fault ReadFault }

func (d journalReadDialer) Dial(context.Context, ReadTarget) (ReadSession, ReadFault) {
	return journalReadSession(d), ReadOK
}

type journalReadInventory struct{ target ReadTarget }

func (i journalReadInventory) ReadTargets(context.Context) (string, []ReadTarget, bool) {
	return "p1", []ReadTarget{i.target}, true
}

func TestCollectorAndReaderEmitJournalLogsWithoutSecrets(t *testing.T) {
	var buf strings.Builder
	report := func(format string, args ...any) { buf.WriteString(fmt.Sprintf(format, args...) + "\n") }

	targets := aceiteEvTargets(true, "a", "b", "c", "f")
	prober := &mapProber{outcomes: map[string]Outcome{}}
	for _, tgt := range targets {
		prober.outcomes[tgt.Address] = Reply
	}
	inv := &fakeInventory{profile: "p1", targets: targets, ok: true}
	c := NewCollector(inv, prober, 4)
	c.SetReporter(report)
	runCycleAt := func(base int) {
		for s := 0; s < Slots; s++ {
			c.Step(context.Background(), s, at(base+s))
		}
	}
	runCycleAt(0)
	prober.outcomes[targets[0].Address] = NoReply
	runCycleAt(10)
	runCycleAt(20)
	runCycleAt(30)
	prober.outcomes[targets[0].Address] = Reply
	runCycleAt(40)
	for _, tgt := range targets[1:4] {
		prober.outcomes[tgt.Address] = NoReply
	}
	runCycleAt(50)
	runCycleAt(60)
	runCycleAt(70)
	for _, tgt := range targets[1:4] {
		prober.outcomes[tgt.Address] = Reply
	}
	runCycleAt(80)

	reader := NewReadCollector(
		journalReadInventory{target: ReadTarget{ID: "dev-journal-1", Stamp: "s1"}},
		journalReadDialer{fault: ReadOK},
		func(string, string, time.Time) bool { return true },
		1,
	)
	reader.SetReporter(report)
	defer reader.Close()
	reader.Step(context.Background(), 0, at(100))
	reader.Step(context.Background(), ReadSlot("dev-journal-1"), at(101))

	out := buf.String()
	for _, want := range []string{
		"pulse network event=start kind=NO_EDGE_ACCESS",
		"pulse network event=end kind=NO_EDGE_ACCESS",
		"pulse burst event=open devices=3",
		"pulse burst event=close devices=3",
		"pulse read event=done device=dev-journal-1 duration=",
		" result=ok",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in journal log:\n%s", want, out)
		}
	}
	if strings.Contains(out, "secret-login-never-logged") {
		t.Fatalf("unexpected secret/identity leaked in journal:\n%s", out)
	}
}
