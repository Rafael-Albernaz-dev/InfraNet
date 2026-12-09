package pulse

import (
	"infradesktop/internal/modules/equipment"
	"time"
)

// PPPReading is the outcome of a single continuous concentrator read.
// Rows are immutable for the lifetime of the observation.
type PPPReading struct {
	Started, ObservedAt time.Time
	Rows                []equipment.PPRow
	Failed              bool
}

const minPPPReadSpacing = 5 * time.Second

// RequestPPPReads advances the same scheduled read, sharing it across requests
// that arrived before it starts. It does not open a second read session.
func (c *ReadCollector) RequestPPPReads(profile string, ids []string, after time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.profile != profile {
		return
	}
	for _, id := range ids {
		e := c.entries[id]
		if e == nil || e.target.Role != equipment.RoleConcentrator || e.lastStarted.After(after) {
			continue
		}
		if after.After(e.requestedAfter) {
			e.requestedAfter = after
		}
	}
}

// PPPReads returns the latest outcomes and a signal that invalidates the view.
func (c *ReadCollector) PPPReads(profile string, ids []string) (map[string]PPPReading, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]PPPReading, len(ids))
	if c.profile == profile && !c.closed {
		for _, id := range ids {
			if e := c.entries[id]; e != nil && e.target.Role == equipment.RoleConcentrator {
				out[id] = e.ppp
			}
		}
	}
	return out, c.pppChanged
}

// Called under mu. Advancing moves the regular slot, keeping the next
// scheduled cycle one full round later. A burst shares one eligible read.
func (e *readEntry) readDue(second, round int, at time.Time) bool {
	if e.busy || terminalReadFault(e.value.Fault) || round < e.next {
		return false
	}
	if e.requestedAfter.IsZero() {
		return e.slot == second
	}
	if at.Sub(e.lastStarted) < minPPPReadSpacing {
		return false
	}
	e.slot = second
	return true
}

func (c *ReadCollector) setPPPReading(e *readEntry, ppp PPPReading) {
	if e.target.Role != equipment.RoleConcentrator {
		return
	}
	e.ppp = ppp
	c.signalPPPReadChange()
}

func (c *ReadCollector) signalPPPReadChange() {
	close(c.pppChanged)
	c.pppChanged = make(chan struct{})
}

func pppReadingFrom(result readResult, fault ReadFault) PPPReading {
	reading := result.reading
	obs := reading.Observation
	ppp := PPPReading{Started: result.started, ObservedAt: reading.PPPAt, Failed: true}
	if fault != ReadOK || obs == nil || obs.Quality.Status != "complete" {
		return ppp
	}
	ppp.Rows, ppp.Failed = obs.Rows, false
	return ppp
}
