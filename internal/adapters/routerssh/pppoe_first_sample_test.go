package routerssh

import (
	"bytes"
	"context"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestLiveMeterPublishesFirstSampleWithoutWaitingSecondReadingFakeClock(t *testing.T) {
	var buf bytes.Buffer
	var mu sync.Mutex
	prev := log.Writer()
	log.SetOutput(&syncTestLogWriter{mu: &mu, buf: &buf})
	defer log.SetOutput(prev)

	h := newFakeClockSamplerHarness(t)
	h.sampler.registry = NewRegistry()
	defer h.sampler.registry.Close()
	ctx, cancel := context.WithDeadline(context.Background(), h.clockNow.Add(60*time.Second))
	defer cancel()
	pubCh := make(chan *equipment.PPReadResult, 4)
	done := make(chan equipment.Code, 1)
	go func() {
		_, c := h.sampler.loop(ctx, func(r *equipment.PPReadResult) equipment.Code {
			select {
			case pubCh <- r:
				return equipment.OK
			case <-ctx.Done():
				return equipment.Cancelled
			}
		})
		done <- c
	}()

	var first *equipment.PPReadResult
	select {
	case first = <-pubCh:
	case <-time.After(time.Second):
		t.Fatal("first sample was not published before waiting for second reading")
	}
	select {
	case <-h.waitEntered:
	case <-time.After(time.Second):
		t.Fatal("sampler did not enter wait after first sample")
	}
	if first.Rows[0].Download == nil || first.Rows[0].Download.Min != 12000 {
		t.Fatalf("first sample missing collector seed rate: %+v", first.Rows[0])
	}
	close(h.waitRelease)
	var second *equipment.PPReadResult
	select {
	case second = <-pubCh:
	case <-time.After(time.Second):
		t.Fatal("refined sample was not published after wait")
	}
	cancel()
	<-done
	if second.Rows[0].Download == nil || second.Rows[0].Download.Min == 12000 {
		t.Fatalf("second sample did not refine rate: %+v", second.Rows[0])
	}
	assertFakeClockLogs(t, &mu, &buf)
	assertFirstSampleKept(t, h.sampler.registry)
}

func assertFirstSampleKept(t *testing.T, r *Registry) {
	t.Helper()
	snaps := r.Snapshots()
	if len(snaps) != 1 || snaps[0].FirstSample == nil || snaps[0].FirstSample.Source != "seed" {
		t.Fatalf("first sample not kept for infranet-inspect conns: %+v", snaps)
	}
}

type fakeClockSamplerHarness struct {
	clockNow    time.Time
	advance     func(time.Duration)
	waitEntered chan struct{}
	waitRelease chan struct{}
	sampler     *ppBandSampler
}

func newFakeClockSamplerHarness(t *testing.T) *fakeClockSamplerHarness {
	t.Helper()
	clockNow := time.Now().UTC().Truncate(time.Second)
	var clockMu sync.Mutex
	nowFn := func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return clockNow }
	advance := func(d time.Duration) { clockMu.Lock(); clockNow = clockNow.Add(d); clockMu.Unlock() }
	row := equipment.PPRow{
		ID: "row-1", RemoteID: "*1", SessionID: "s1", Login: "subscriber-secret",
		Address: "198.51.100.77", Caller: "02:00:00:00:00:01",
		Uptime:   equipment.PPInterval{Known: true, Min: int64(time.Hour), Max: int64(time.Hour + time.Second)},
		Download: &equipment.PPRate{Min: 12000, Max: 12500}, Upload: &equipment.PPRate{Min: 4000, Max: 4500},
	}
	target := &equipment.PPReadTarget{
		Observation: equipment.PPObservation{Provenance: equipment.PPProvenance{
			Version: "7.14.3", RouterUptime: equipment.PPInterval{Known: true, Min: int64(24 * time.Hour), Max: int64(24*time.Hour + time.Second)},
		}},
		Rows: []equipment.PPRow{row}, Prepared: clockNow,
	}
	h := &fakeClockSamplerHarness{clockNow: clockNow, advance: advance, waitEntered: make(chan struct{}), waitRelease: make(chan struct{})}
	calls, rx1, tx1, rx2, tx2 := 0, uint64(1000), uint64(2000), uint64(3000), uint64(6000)
	h.sampler = &ppBandSampler{
		deviceID: "dev-fake-clock", scope: ppScopeLive, origin: clockNow,
		started: equipment.PPTime(clockNow), target: target, now: nowFn,
		wait: func(waitCtx context.Context, d time.Duration) equipment.Code {
			select {
			case <-h.waitEntered:
			default:
				close(h.waitEntered)
			}
			select {
			case <-h.waitRelease:
				advance(d)
				return equipment.OK
			case <-waitCtx.Done():
				return equipment.Cancelled
			}
		},
	}
	h.sampler.sampleFn = func() ([]equipment.PPTunnel, equipment.Code) {
		calls++
		begin := h.sampler.elapsedNS()
		advance(50 * time.Millisecond)
		rx, tx := &rx1, &tx1
		up, rUp := row.Uptime, target.Observation.Provenance.RouterUptime
		if calls >= 2 {
			rx, tx = &rx2, &tx2
			up.Min += int64(2 * time.Second)
			up.Max += int64(2 * time.Second)
			rUp.Min += int64(2 * time.Second)
			rUp.Max += int64(2 * time.Second)
		}
		return []equipment.PPTunnel{{
			ID: "*1", Name: "<pppoe-subscriber-secret>", Login: row.Login, Caller: row.Caller, Address: row.Address,
			Uptime: up, RouterUptime: rUp, RX: rx, TX: tx,
			Sample: equipment.PPInterval{Known: true, Min: begin, Max: h.sampler.elapsedNS()},
		}}, equipment.OK
	}
	return h
}

func assertFakeClockLogs(t *testing.T, mu *sync.Mutex, buf *bytes.Buffer) {
	t.Helper()
	mu.Lock()
	logged := buf.String()
	mu.Unlock()
	stages := []string{
		"stage=seed", "event=first_sample", "stage=sample_1",
		"stage=wait", "stage=sample_2", "event=refined_sample",
	}
	for _, want := range stages {
		if !strings.Contains(logged, want) {
			t.Fatalf("missing stage log %q in %s", want, logged)
		}
	}
	if strings.Contains(logged, "198.51.100.77") || strings.Contains(logged, "subscriber-secret") {
		t.Fatalf("subscriber data leaked in logs: %s", logged)
	}
}

type syncTestLogWriter struct {
	mu  *sync.Mutex
	buf *bytes.Buffer
}

func (w *syncTestLogWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.Write(p)
}
