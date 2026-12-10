package pulse

import (
	"context"
	"sort"
	"time"

	"infradesktop/internal/modules/equipment"
)

const APRegistrationInterval = 2 * time.Second
const apRegistrationRetention = 30 * time.Second

type APRegistrationSession interface {
	ReadAPRegistration(context.Context) (*equipment.RadioReading, equipment.Code)
}

type apRegistrationSample struct {
	completedStart, completedAt time.Time
	started                     time.Time
	reading                     *equipment.RadioReading
	code                        equipment.Code
	running                     bool
	cancel                      context.CancelFunc
	changed                     chan struct{}
}

// APStationSignals projects the same sample to every requester of an AP. Demand
// expires with the request: work is admitted immediately or retried by the UI.
func (c *ReadCollector) APStationSignals(profile string, stations []equipment.APStation, now time.Time) []equipment.APStationSignal {
	c.mu.Lock()
	defer c.mu.Unlock()
	result := make([]equipment.APStationSignal, len(stations))
	due := make(map[string]*readEntry)
	for i, station := range stations {
		result[i] = equipment.APStationSignal{Code: equipment.APRegistrationUnreachable}
		e := c.entries[station.AP]
		if c.closed || c.profile != profile || e == nil || e.target.Role != equipment.RoleAP {
			continue
		}
		result[i] = e.stationSignal(station, now)
		if !e.registration.running && !e.busy && now.Sub(e.registration.started) >= APRegistrationInterval {
			due[station.AP] = e
		}
	}
	c.startDemandedAPs(profile, due, now)
	return result
}

func (e *readEntry) stationSignal(station equipment.APStation, now time.Time) equipment.APStationSignal {
	if code := e.registrationConnectionFault(); code != equipment.OK {
		return equipment.APStationSignal{Code: code}
	}
	sample := e.registration
	if sample.code == equipment.APRegistrationStationMode {
		if e.session == nil {
			return equipment.APStationSignal{Code: equipment.APRegistrationUnreachable}
		}
		return equipment.APStationSignal{Code: sample.code}
	}
	if sample.code == equipment.Revision || sample.code == equipment.TrustChanged || sample.code == equipment.APRegistrationAuthFailed {
		return equipment.APStationSignal{Code: sample.code}
	}
	signal := station.Signal(sample.reading)
	at, err := time.Parse(time.RFC3339Nano, signal.At)
	if err != nil || now.Sub(at) >= apRegistrationRetention {
		signal = equipment.APStationSignal{}
	}
	signal.Code = sample.code
	if e.session == nil || signal.At == "" && (signal.Code == "" || signal.Code == equipment.OK) {
		signal.Code = equipment.APRegistrationUnreachable
	}
	return signal
}

func (c *ReadCollector) startDemandedAPs(profile string, due map[string]*readEntry, now time.Time) {
	entries := make([]*readEntry, 0, len(due))
	for _, e := range due {
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].registration.started.Equal(entries[j].registration.started) {
			return entries[i].target.ID < entries[j].target.ID
		}
		return entries[i].registration.started.Before(entries[j].registration.started)
	})
	for _, e := range entries {
		session, ok := e.session.(APRegistrationSession)
		if !ok || terminalReadFault(e.value.Fault) {
			continue
		}
		select {
		case c.registrationSlots <- struct{}{}:
			c.startDemandedAP(profile, e, session, now)
		default:
			return
		}
	}
}

func (c *ReadCollector) startDemandedAP(profile string, e *readEntry, session APRegistrationSession, now time.Time) {
	e.registration.started, e.registration.running = now, true
	ctx, cancel := context.WithTimeout(e.ctx, 4500*time.Millisecond)
	e.registration.cancel = cancel
	go c.readDemandedAP(ctx, profile, e, session, now)
}

func (e *readEntry) registrationChanged() <-chan struct{} {
	if e.registration.changed == nil {
		e.registration.changed = make(chan struct{})
	}
	return e.registration.changed
}

func (e *readEntry) notifyRegistration() {
	if e.registration.changed != nil {
		close(e.registration.changed)
		e.registration.changed = nil
	}
}

func (c *ReadCollector) readDemandedAP(
	ctx context.Context, profile string, e *readEntry, session APRegistrationSession, started time.Time,
) {
	defer func() { <-c.registrationSlots }()
	reading, code := session.ReadAPRegistration(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	e.registration.running = false
	defer e.notifyRegistration()
	if ctx.Err() != nil {
		code = equipment.APRegistrationTimeout
	}
	e.registration.cancel()
	e.registration.cancel = nil
	if !c.currentEntry(profile, e) || e.session == nil || e.busy || e.registration.started != started {
		return
	}
	e.completeAPRegistration(started, time.Now(), reading, code)
}

func (e *readEntry) completeAPRegistration(started, finished time.Time, reading *equipment.RadioReading, code equipment.Code) {
	sample := &e.registration
	sample.started = started
	sample.completedStart, sample.completedAt = started, finished
	sample.code = code
	if code == equipment.OK || code == equipment.APRegistrationStationMode {
		sample.reading = reading
	}
}

func (e *readEntry) recordRegularAPRegistration(result readResult) {
	r := result.reading
	code := r.APRegistrationCode
	if r.APRegistration != nil {
		code = equipment.OK
	}
	if code == "" {
		return
	}
	started := r.APRegistrationStart
	if started.IsZero() {
		started = result.at
	}
	e.completeAPRegistration(started, time.Now(), r.APRegistration, code)
}

// SetAPRegistrationSlots shares the ceiling across company collectors.
// Composition calls it before starting or exposing the reader.
func (c *ReadCollector) SetAPRegistrationSlots(slots chan struct{}) {
	if slots != nil {
		c.registrationSlots = slots
	}
}
