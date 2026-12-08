package pulse

import (
	"context"
	"testing"
	"time"
)

type fixedRTTProber struct {
	samples []Sample
}

func (p *fixedRTTProber) ProbeSample(context.Context, string) Sample {
	sample := p.samples[0]
	p.samples = p.samples[1:]
	return sample
}

func (p *fixedRTTProber) Probe(ctx context.Context, address string) Outcome {
	return p.ProbeSample(ctx, address).Outcome
}

func TestCollectorPublishesEachProbeWithItsMeasuredRTT(t *testing.T) {
	target := Target{ID: "equipment", Address: "192.0.2.10"}
	rtt := 12 * time.Millisecond
	prober := &fixedRTTProber{samples: []Sample{
		{Outcome: Reply, RTT: rtt}, {Outcome: Reply, RTT: rtt}, {Outcome: Reply, RTT: rtt}, {Outcome: NoReply},
	}}
	presence := &capturePresence{}
	collector := NewCollector(&fakeInventory{profile: "p", targets: []Target{target}, ok: true}, prober, 1)
	collector.SetPresenceStore(presence)
	for offset := range 4 * Slots {
		now := at(offset)
		collector.Step(context.Background(), offset%Slots, now)
		if offset%Slots != Slot(target.ID) {
			continue
		}
		sample := presence.snaps[len(presence.snaps)-1].Devices[target.ID].ProbeSample
		wantRTT := rtt
		if offset/Slots == 3 {
			wantRTT = 0
		}
		if !sample.At.Equal(now) || sample.RTT != wantRTT {
			t.Errorf("probe at %s = %+v, want RTT %s", now, sample, wantRTT)
		}
	}
	snap, ok := collector.Snapshot("p", at(4*Slots))
	metrics := snap.Devices[target.ID].LatencyLoss
	if !ok || !metrics.Known || metrics.Latency != rtt || metrics.LossPercent != 25 {
		t.Fatalf("summary: %+v", metrics)
	}
}
