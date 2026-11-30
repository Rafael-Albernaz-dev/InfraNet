package pulse

import (
	"context"
	"time"
)

func (c *Collector) syncSamples(targets []Target, profile string) {
	next := make(map[string][]Sample, len(targets))
	old := make(map[string]string, len(c.targets))
	if profile == c.profile {
		for _, target := range c.targets {
			old[target.ID] = target.Address
		}
	}
	for _, target := range targets {
		next[target.ID] = nil
		if old[target.ID] == target.Address {
			next[target.ID] = c.samples[target.ID]
		}
	}
	c.samples = next
	c.sampleTargets = make(map[string]Target, len(targets))
	for _, target := range targets {
		c.sampleTargets[target.ID] = target
	}
}
func (c *Collector) probe(ctx context.Context, address string) Sample {
	if prober, ok := c.prober.(TimedProber); ok {
		return prober.ProbeSample(ctx, address)
	}
	return Sample{Outcome: c.prober.Probe(ctx, address)}
}
func (c *Collector) routeInterface(addr string) string {
	c.mu.Lock()
	local := c.localNet
	c.mu.Unlock()
	if local == nil {
		return ""
	}
	return local.RouteInterface(addr)
}
func (c *Collector) syncEdgeIfaces(targets []Target, profile string) {
	if profile != c.profile || len(c.edgeIfaces) == 0 {
		c.edgeIfaces = nil
		return
	}
	next := map[string]string{}
	for _, target := range targets {
		if !target.Edge {
			continue
		}
		if prev, ok := c.sampleTargets[target.ID]; ok && prev == target && c.edgeIfaces[target.ID] != "" {
			next[target.ID] = c.edgeIfaces[target.ID]
		}
	}
	c.edgeIfaces = next
}
func cloneEdgeIfaces(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
func applyNetworkReason(snap *Snapshot, local LocalNetwork, targets []Target, edgeIfaces map[string]string) {
	switch snap.Network {
	case NoResponse:
		snap.Reason = ReasonNoReply
	case EdgeUnreachable:
		snap.Reason = ReasonEdgeSilent
	default:
		return
	}
	if snap.Network == NoResponse && local != nil && !local.Online() {
		snap.Reason = ReasonLocalOffline
		return
	}
	if iface, ok := downEdgesInterface(local, targets, snap.Devices, edgeIfaces); ok {
		snap.Reason = ReasonVPNDown
		snap.ReasonInterface = iface
	}
}
func downEdgesInterface(
	local LocalNetwork,
	targets []Target,
	devices map[string]DeviceStatus,
	edgeIfaces map[string]string,
) (string, bool) {
	if local == nil {
		return "", false
	}
	chosen := ""
	edges := 0
	for _, target := range targets {
		if !target.Edge || devices[target.ID].LastReply.IsZero() {
			continue
		}
		edges++
		iface := edgeIfaces[target.ID]
		if iface == "" || local.InterfaceUp(iface) {
			return "", false
		}
		if chosen == "" {
			chosen = iface
		}
	}
	return chosen, edges > 0 && chosen != ""
}
func (c *Collector) recordSample(tracker *Tracker, target Target, sample Sample, iface string, scheduled time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tracker != c.tracker || c.sampleTargets[target.ID] != target {
		return
	}
	if target.Edge && sample.Outcome == Reply && iface != "" {
		if c.edgeIfaces == nil {
			c.edgeIfaces = map[string]string{}
		}
		c.edgeIfaces[target.ID] = iface
	}
	tracker.recordScheduled(target, sample.Outcome, sample.At, scheduled)
	// Permission failures invalidate the displayed metric until three new probes.
	if sample.Outcome == ProbeUnavailable {
		c.samples[target.ID] = nil
		return
	}
	samples, present := c.samples[target.ID]
	if !present {
		return
	}
	first := 0
	for first < len(samples) && sample.At.Sub(samples[first].At) > SampleWindow {
		first++
	}
	samples = append(append([]Sample(nil), samples[first:]...), sample)
	c.samples[target.ID] = samples
}
