package pulse

import (
	"context"
	"sync"
	"time"
)

// Called under mu. An explicit PPP request can advance a regular read and
// moves the next deadline with it. The current SSH session remains in use.
func (e *readEntry) readDue(tick, round int, at time.Time) bool {
	if e.busy || terminalReadFault(e.value.Fault) || round < e.next {
		return false
	}
	if e.requestedAfter.IsZero() {
		if !e.regularReadDue(tick, at) {
			return false
		}
	} else if at.Sub(e.lastStarted) < minPPPReadSpacing {
		return false
	}
	e.lastScheduled, e.nextDue = at, at.Add(e.interval)
	return true
}

func (e *readEntry) regularReadDue(tick int, at time.Time) bool {
	// Preserve the first default read's original slot. Once a read has started,
	// deadlines permit the next available tick to recover from scheduler stalls.
	if e.lastScheduled.IsZero() && e.interval == ReadSlots*time.Second {
		return tick%ReadSlots == ReadSlot(e.target.ID)
	}
	if e.nextDue.IsZero() {
		e.nextDue = rephaseDue(e.target.ID, e.interval, e.interval, tick, at, e.lastScheduled)
	}
	return tickDue(at, e.nextDue)
}

func (c *ReadCollector) dispatchReads(ctx context.Context, profile string, round int, at time.Time, entries []*readEntry) {
	var workers sync.WaitGroup
	defer workers.Wait()
	for i, entry := range entries {
		select {
		case c.slots <- struct{}{}:
			if ctx.Err() == nil {
				workers.Go(func() {
					defer func() { <-c.slots }()
					c.readOne(ctx, profile, round, at, entry)
				})
				continue
			}
			<-c.slots
		case <-ctx.Done():
		}
		for _, waiting := range entries[i:] {
			c.finishRead(waiting)
		}
		return
	}
}
