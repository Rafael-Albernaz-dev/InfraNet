package presentation

import (
	"context"
	"strings"
	"sync"

	"infradesktop/internal/adapters/routerssh/pppoeparse"
)

// The installed collector already streams one RouterOS row per output frame.
type consolePingMeasurement struct {
	mu      sync.Mutex
	feed    *pingMeasurementFeed
	address string
	sent    int
	replies int
	totalNS int64
}

type PingMeasurement struct {
	Code        string   `json:"code,omitempty"`
	Version     int      `json:"version"`
	AverageNS   *float64 `json:"average_ns,omitempty"`
	LossPercent float64  `json:"loss_percent"`
}

func (t *terminalStreams) pingMeasurement(owner uint, start TerminalPingStart) *consolePingMeasurement {
	if start.Row == "" || start.AP != "" {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, lease := range t.windows {
		ping := lease.target.Ping
		if lease.owner == owner && ping != nil && ping.Device == start.Device &&
			ping.Row == start.Row && ping.Observation == start.Observation && ping.AP == "" {
			return &consolePingMeasurement{feed: lease.measurement, address: lease.target.Address}
		}
	}
	return nil
}

func (p *consolePingMeasurement) add(line string) (PingMeasurement, bool) {
	probe, ok := pppoeparse.ParsePingWindowLine(strings.TrimSpace(line), p.address)
	if !ok {
		return PingMeasurement{}, false
	}
	if probe.Sequence != p.sent {
		return PingMeasurement{}, false
	}
	p.sent++
	if probe.RTT != nil && (probe.Status == "" || probe.Status == "echo reply") {
		p.replies++
		p.totalNS += *probe.RTT
	}
	result := PingMeasurement{
		LossPercent: float64(p.sent-p.replies) * 100 / float64(p.sent),
	}
	if p.replies > 0 {
		average := float64(p.totalNS) / float64(p.replies)
		result.AverageNS = &average
	}
	return result, true
}

func (p *consolePingMeasurement) publish(data []byte) {
	if p == nil || p.feed == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if result, ok := p.add(string(data)); ok {
		p.feed.publish(result)
	}
}

// Report the console outcome even when it ended before an ICMP row arrived.
func (p *consolePingMeasurement) finish(code string) {
	if p == nil || p.feed == nil || code == "CANCELLED" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if code == "" || code == "OK" {
		if p.sent > 0 {
			return
		}
		code = "PING_NO_SAMPLES"
	}
	p.feed.publish(PingMeasurement{Code: code})
}

type pingMeasurementFeed struct {
	mu      sync.Mutex
	value   PingMeasurement
	changed chan struct{}
}

func (f *pingMeasurementFeed) publish(value PingMeasurement) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value.Version = f.value.Version + 1
	f.value = value
	close(f.changed)
	f.changed = make(chan struct{})
}

func (f *pingMeasurementFeed) snapshot() (PingMeasurement, <-chan struct{}) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value, f.changed
}

// WaitPingMeasurement is a read of the measurements from this console ticket.
func (a *App) WaitPingMeasurement(ctx context.Context, ticket string, after int) *PingMeasurement {
	t := &a.terminals
	t.mu.Lock()
	entry := t.windows[ticket]
	t.mu.Unlock()
	if entry.measurement == nil {
		return nil
	}
	value, changed := entry.measurement.snapshot()
	if value.Version > after {
		return &value
	}
	select {
	case <-changed:
	case <-entry.done:
	case <-ctx.Done():
		return nil
	}
	value, _ = entry.measurement.snapshot() // ignored: this wait has already finished.
	if value.Version > after {
		return &value
	}
	return nil
}
