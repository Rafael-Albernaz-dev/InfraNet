package pulse

import (
	"context"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestPolicyChangeCountsOnlyNewFailures(t *testing.T) {
	tracker := NewTracker()
	target := a
	tracker.Sync([]Target{target, b})
	tracker.Record(target, Reply, at(0))
	tracker.Record(b, Reply, at(0))
	for _, sec := range []int{10, 20} {
		tracker.Record(target, NoReply, at(sec))
		tracker.Record(b, Reply, at(sec+1))
	}
	target.Policy.LossesToOffline = 5
	tracker.Sync([]Target{target, b})
	tracker.Record(a, NoReply, at(22)) // A probe still carrying the previous policy.
	for i := 1; i <= 5; i++ {
		sec := 20 + i*10
		tracker.Record(target, NoReply, at(sec))
		tracker.Record(b, Reply, at(sec+1))
		status := tracker.Snapshot(at(sec + 1)).Devices[target.ID]
		if i < 5 && status.State != Online {
			t.Fatalf("new loss %d: got %q before the new threshold", i, status.State)
		}
		if i == 5 && (status.State != Offline || !status.Since.Equal(at(30))) {
			t.Fatalf("new loss %d: state=%q since=%v", i, status.State, status.Since)
		}
	}
}

func TestPresenceFreshnessFollowsPingInterval(t *testing.T) {
	tracker := NewTracker()
	target := a
	target.Policy.PingSeconds = 60
	tracker.Sync([]Target{target, b})
	tracker.Record(target, Reply, at(0))
	tracker.Record(b, Reply, at(0))
	for _, tc := range []struct {
		age            int
		slow, standard State
	}{{100, Online, Unknown}, {180, Online, Unknown}, {181, Unknown, Unknown}} {
		snap := tracker.Snapshot(at(tc.age))
		if snap.Devices[target.ID].State != tc.slow || snap.Devices[b.ID].State != tc.standard {
			t.Fatalf("age=%d: slow=%q default=%q", tc.age, snap.Devices[target.ID].State, snap.Devices[b.ID].State)
		}
	}
}

func TestSlowPingKeepsFreshLatencyUntilThePresenceDeadline(t *testing.T) {
	target := a
	target.Policy.PingSeconds = 120
	rtt := 12 * time.Millisecond
	samples := []Sample{{Outcome: Reply, RTT: rtt}, {Outcome: Reply, RTT: rtt}, {Outcome: Reply, RTT: rtt}}
	inv := &fakeInventory{profile: "empresa", targets: []Target{target}, ok: true}
	collector := NewCollector(inv, &fixedRTTProber{samples: samples}, 1)
	phase := slotHash(target.ID, target.Policy.PingSeconds)
	for i := 0; i <= phase+240; i++ {
		collector.Step(context.Background(), i%Slots, at(i))
	}
	last := phase + 240
	snap, _ := collector.Snapshot("empresa", at(last+100)) // ignored: The fixture company stays active.
	if d := snap.Devices[target.ID]; d.State != Online || !d.LatencyLoss.Known || d.LatencyLoss.Latency != rtt {
		t.Fatalf("fresh slow ping: %+v", d)
	}
	snap, _ = collector.Snapshot("empresa", at(last+361)) // ignored: The fixture company stays active.
	if d := snap.Devices[target.ID]; d.State != Unknown || d.LatencyLoss.Known {
		t.Fatalf("expired slow ping: %+v", d)
	}
}

func TestReadPolicyChangeKeepsOpenSSHSession(t *testing.T) {
	target := alvo
	collector, dialer, inv := montar(4, target)
	defer collector.Close()
	ciclo(collector, 0)
	target.ReadSeconds = 120
	inv.set("empresa", target)
	// Once the change is observed, there is no second read at the old pace.
	ciclo(collector, 1)
	if got := dialer.reads[target.ID]; got != 1 {
		t.Fatalf("old read interval still in effect: %d reads", got)
	}
	ciclo(collector, 2)
	if dialer.count(target.ID) != 1 || dialer.reads[target.ID] != 2 {
		t.Fatalf("after rephasing: %d dials, %d reads", dialer.count(target.ID), dialer.reads[target.ID])
	}
}

const cadenceLoadDevices = 2000
const cadenceLoadSeconds = 600

func mixedCadenceTargets() ([]Target, []ReadTarget) {
	pings := make([]Target, 0, cadenceLoadDevices)
	reads := make([]ReadTarget, 0, cadenceLoadDevices)
	for i := range cadenceLoadDevices {
		id := fmt.Sprintf("sim-%04d", i)
		policy := equipment.PulsePolicy{
			PingSeconds:     []int{10, 23, 60, 300}[i%4],
			LossesToOffline: []int{3, 5, 7, 10}[i%4],
			ReadSeconds:     []int{60, 119, 240, 480}[i%4],
		}
		pings = append(pings, Target{ID: id, Address: id, Policy: policy})
		reads = append(reads, ReadTarget{ID: id, Role: equipment.RoleAP, Stamp: "ep", ReadSeconds: policy.ReadSeconds})
	}
	return pings, reads
}

type cadenceLoadProbe struct {
	hits chan string
}

func (p *cadenceLoadProbe) Probe(_ context.Context, id string) Outcome {
	p.hits <- id
	return Reply
}

func checkCadenceTick(t *testing.T, tick, phase, interval, calls int, id string) {
	t.Helper()
	want := 0
	if tick >= phase {
		want = 1 + (tick-phase)/interval
	}
	delay := tick - (phase + calls*interval)
	if calls > want || delay > interval {
		t.Fatalf("%s at tick %d: %d calls (expected %d, delay %ds)", id, tick, calls, want, delay)
	}
}

func TestMixedPoliciesSpreadTwoThousandDevicesAcrossTenMinutes(t *testing.T) {
	pings, reads := mixedCadenceTargets()
	prober := &cadenceLoadProbe{hits: make(chan string, len(pings))}
	inv := &fakeInventory{profile: "empresa", targets: pings, ok: true}
	pingCollector := NewCollector(inv, prober, 16)
	readCollector, dialer, _ := montar(4, reads...)
	defer readCollector.Close()
	ctx := context.Background()
	pingCount := make(map[string]int, len(pings))
	peakPings, peakReads, readTotal := 0, 0, 0
	var pingDelay, readDelay int
	for tick := range cadenceLoadSeconds {
		now := at(tick)
		pingCollector.Step(ctx, tick%Slots, now)
		readCollector.Step(ctx, tick%ReadSlots, now)
		peakPings = max(peakPings, len(prober.hits))
		for len(prober.hits) != 0 {
			pingCount[<-prober.hits]++
		}
		previous := readTotal
		readTotal = 0
		for i, read := range reads {
			ping, pingInterval := pings[i], pings[i].Policy.PingSeconds
			pingPhase, readPhase := slotHash(ping.ID, pingInterval), slotHash(read.ID, read.ReadSeconds)
			checkCadenceTick(t, tick, pingPhase, pingInterval, pingCount[ping.ID], ping.ID)
			checkCadenceTick(t, tick, readPhase, read.ReadSeconds, dialer.reads[read.ID], read.ID)
			pingDelay = max(pingDelay, tick-(pingPhase+pingCount[ping.ID]*pingInterval)+1)
			readDelay = max(readDelay, tick-(readPhase+dialer.reads[read.ID]*read.ReadSeconds)+1)
			readTotal += dialer.reads[read.ID]
		}
		peakReads = max(peakReads, readTotal-previous)
	}
	t.Logf("simulated delay: ping=%ds SSH=%ds; peak/s: ping=%d SSH=%d; open SSH=%d",
		pingDelay, readDelay, peakPings, peakReads, dialer.openSessions())
	if peakPings >= len(pings)/4 || peakReads >= len(reads)/4 || dialer.openSessions() != len(reads) {
		t.Fatalf("work clustered or sessions missing")
	}
	for _, read := range reads {
		if got := dialer.count(read.ID); got != 1 {
			t.Fatalf("target %s dialled %d times", read.ID, got)
		}
	}
}
