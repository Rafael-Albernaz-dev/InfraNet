package pulse

import (
	"context"
	"sync"
	"time"
)

// SetReporter wires the process journal before collection starts.
func (c *Collector) SetReporter(report func(string, ...any)) { c.report = report }

// SetReporter wires the process journal before collection starts.
func (c *ReadCollector) SetReporter(report func(string, ...any)) { c.report = report }

func (c *Collector) logSnapshotTransitions(tracker *Tracker, snap Snapshot) {
	if c.report == nil {
		return
	}
	c.mu.Lock()
	if c.tracker != tracker {
		c.mu.Unlock()
		return
	}
	prevKind := NetworkEventKind(c.loggedNetwork)
	currKind := NetworkEventKind(snap.Network)
	c.loggedNetwork = snap.Network
	prevLinks := c.loggedLinks
	c.loggedLinks = connectivityStatus{edgeDown: !snap.EdgeDownSince.IsZero(), gatewayDown: !snap.GatewayDownSince.IsZero()}
	links := c.loggedLinks
	prevBursts := c.loggedBursts
	currBursts := make(map[time.Time]int, len(snap.Bursts))
	for _, b := range snap.Bursts {
		currBursts[b.Start] = len(b.Members)
	}
	c.loggedBursts = currBursts
	c.mu.Unlock()
	c.logConnectivity(EventEdgeNoResponse, prevLinks.edgeDown, links.edgeDown)
	c.logConnectivity(EventGatewayNoResponse, prevLinks.gatewayDown, links.gatewayDown)
	if prevKind != "" && prevKind != currKind {
		c.report("pulse network event=end kind=%s", prevKind)
	}
	if currKind != "" && currKind != prevKind {
		iface := snap.ReasonInterface
		if iface == "" {
			iface = "-"
		}
		c.report("pulse network event=start kind=%s reason=%s iface=%s", currKind, snap.Reason, iface)
	}
	for start, n := range prevBursts {
		if currBursts[start] == 0 {
			c.report("pulse burst event=close devices=%d", n)
		}
	}
	for start, n := range currBursts {
		if prevBursts[start] == 0 {
			c.report("pulse burst event=open devices=%d", n)
		}
	}
}

type connectivityStatus struct {
	edgeDown, gatewayDown bool
}

func (c *Collector) logConnectivity(kind string, before, after bool) {
	if before == after {
		return
	}
	if after {
		c.report("pulse connectivity event=start kind=%s", kind)
		return
	}
	c.report("pulse connectivity event=end kind=%s", kind)
}

func readResultCode(session ReadSession, fault ReadFault) string {
	if session == nil && fault == ReadOK {
		return string(ReadLost)
	}
	if fault == ReadOK {
		return "ok"
	}
	return string(fault)
}

func (c *ReadCollector) logReadDone(deviceID string, duration time.Duration, session ReadSession, fault ReadFault) {
	if c.report == nil {
		return
	}
	c.report("pulse read event=done device=%s duration=%d result=%s",
		deviceID, max(int64(0), duration.Milliseconds()), readResultCode(session, fault))
}

func (c *ReadCollector) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	c.runReadTicks(ctx, ticker.C)
}
func (c *ReadCollector) runReadTicks(ctx context.Context, ticks <-chan time.Time) {
	var workers sync.WaitGroup
	defer workers.Wait()
	defer c.Close()
	done := make(chan int, ReadSlots)
	busy := [ReadSlots]bool{}
	launch := func(second int, at time.Time) {
		if second == 0 {
			c.refreshRead(ctx)
		}
		if busy[second] || ctx.Err() != nil {
			return
		}
		busy[second] = true
		workers.Add(1)
		go func() {
			defer workers.Done()
			c.readSlot(ctx, second, at)
			done <- second
		}()
	}
	second := 0
	launch(second, time.Now())
	for {
		select {
		case <-ctx.Done():
			return
		case s := <-done:
			busy[s] = false
		case at := <-ticks:
			second = (second + 1) % ReadSlots
			launch(second, at)
		}
	}
}
