package composition

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/adapters/icmpprobe"
	"infradesktop/internal/modules/pulse"
)

type timedCollectorPingFixture struct{}

func (timedCollectorPingFixture) Run(context.Context, string, []string, []string) ([]byte, error) {
	return []byte("icmp_seq=1 ttl=64 time=12.0 ms"), nil
}

func TestCollectorPingLimiterKeepsTimedProbeCapability(t *testing.T) {
	var p pulse.Prober = limitedCollectorPing{
		slots: make(chan struct{}, 1), probe: icmpprobe.Probe{Runner: timedCollectorPingFixture{}},
	}
	timed, ok := p.(pulse.TimedProber)
	if !ok {
		t.Fatal("the collector ping limiter discarded measured RTT")
	}
	sample := timed.ProbeSample(context.Background(), "192.0.2.10")
	if sample.Outcome != pulse.Reply || sample.RTT != 12*time.Millisecond {
		t.Fatalf("want reply at 12 ms, got %+v", sample)
	}
}
