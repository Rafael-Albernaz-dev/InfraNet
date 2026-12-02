package routerssh

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestLiveSampleCadenceIncludesReadingAndPublishingTime(t *testing.T) {
	for _, tc := range []struct {
		name string
		read time.Duration
		gap  time.Duration
	}{
		{"steady", 800 * time.Millisecond, 2 * time.Second},
		{"slow reading", 2500 * time.Millisecond, 2700 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newFakeClockSamplerHarness(t)
			var starts []time.Time
			read := h.sampler.sampleFn
			h.sampler.sampleFn = func() ([]equipment.PPTunnel, equipment.Code) {
				starts = append(starts, h.sampler.currentTime())
				h.advance(tc.read - 50*time.Millisecond)
				return read()
			}
			h.sampler.wait = func(_ context.Context, delay time.Duration) equipment.Code {
				h.advance(delay)
				return equipment.OK
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			_, code := h.sampler.loop(ctx, func(*equipment.PPReadResult) equipment.Code {
				if len(starts) == 3 {
					return equipment.Cancelled
				}
				h.advance(200 * time.Millisecond)
				return equipment.OK
			})
			if code != equipment.Cancelled || len(starts) != 3 {
				t.Fatalf("expected three reads and cancellation, got %d reads with %s", len(starts), code)
			}
			if got := starts[2].Sub(starts[1]); got != tc.gap {
				t.Fatalf("interval between consecutive SSH reads = %v, want %v", got, tc.gap)
			}
		})
	}
}
