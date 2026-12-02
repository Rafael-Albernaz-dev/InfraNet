package composition

import (
	"context"
	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/pppoe"
	"infradesktop/internal/modules/pulse"
	"time"
)

type identityReadSession struct {
	pulse.ReadSession
	inventory           liveInventory
	profile             string
	target              equipment.PPTarget
	previous            []equipment.PPTunnel
	previousObservation *equipment.PPObservation
	clock               *inventory.Service
	ping                *pulse.Collector
}

func (s *identityReadSession) Read(ctx context.Context, target pulse.ReadTarget) (pulse.Reading, pulse.ReadFault) {
	s.seedSessionContext(ctx)
	started := time.Now()
	reading, fault := s.ReadSession.Read(ctx, target)
	if fault != pulse.ReadOK {
		recordLiveReadFailure(ctx, s.inventory.store, s.ping, liveReadFailure{
			profile: s.profile, target: s.target, started: started, fault: fault,
		})
		if s.markGap(ctx) != equipment.OK {
			return pulse.Reading{}, fault
		}
		return reading, fault
	}
	s.markMissingSessions(ctx, reading)
	if reading.Identity == "" {
		return reading, fault
	}
	profile, active := s.inventory.access.ActiveProfile(ctx)
	if !active || profile != s.profile {
		return pulse.Reading{}, pulse.ReadLost
	}
	current, code := s.verifyLiveTarget(ctx, profile)
	if code != equipment.OK {
		return pulse.Reading{}, pulse.ReadLost
	}
	if reading.At.IsZero() {
		reading.At = time.Now()
	}
	s.prepareSessions(&reading)
	if code := s.publishReading(ctx, profile, reading); code != equipment.OK {
		return pulse.Reading{}, pulse.ReadLost
	}
	s.previous = reading.Tunnels
	if reading.Observation != nil {
		s.previousObservation = reading.Observation
	}
	if current.Identity == reading.Identity {
		return reading, fault
	}
	code = s.inventory.store.UpdateEquipment(ctx, profile, func(state *equipment.State) equipment.Code {
		current, code := liveIdentityDevice(state, s.target)
		if code != equipment.OK {
			return code
		}
		current.Identity = reading.Identity
		return equipment.OK
	})
	if code != equipment.OK {
		return pulse.Reading{}, pulse.ReadLost
	}
	return reading, fault
}

func (s *identityReadSession) verifyLiveTarget(ctx context.Context, profile string) (equipment.Device, equipment.Code) {
	// ignored: only checking whether the store supports EquipmentModSeq.
	if _, isSQLite := s.inventory.store.(equipmentModSeqStore); isSQLite {
		fresh, code := s.inventory.store.ReadPPTarget(ctx, profile, s.target.Device.ID, false)
		if code != equipment.OK {
			return equipment.Device{}, code
		}
		if fresh.Device.Revision != s.target.Device.Revision || !fresh.Device.Active ||
			equipment.PPConnection(fresh.Device) != equipment.PPConnection(s.target.Device) ||
			fresh.Credential.Metadata.Revision != s.target.Credential.Metadata.Revision {
			return equipment.Device{}, equipment.Revision
		}
		return fresh.Device, equipment.OK
	}
	state, code := s.inventory.store.ReadEquipment(ctx, profile)
	if code != equipment.OK {
		return equipment.Device{}, code
	}
	current, code := liveIdentityDevice(&state, s.target)
	if code != equipment.OK {
		return equipment.Device{}, code
	}
	return *current, equipment.OK
}

// markGap records that the session list was not read in this cycle.
func (s *identityReadSession) markGap(ctx context.Context) equipment.Code {
	if store, ok := s.inventory.store.(pulseReadingStore); ok {
		return store.MarkPulseGap(ctx, s.profile, s.target, time.Now())
	}
	return equipment.OK
}

// markMissingSessions keeps the device reading of a concentrator whose session
// list failed in this cycle and only records the collection gap.
func (s *identityReadSession) markMissingSessions(ctx context.Context, reading pulse.Reading) {
	if s.target.Device.Role == equipment.RoleConcentrator && reading.Observation == nil {
		// ignored: a failed gap mark is retried by the next failed cycle; the device reading still counts.
		_ = s.markGap(ctx)
	}
}

func liveIdentityDevice(state *equipment.State, target equipment.PPTarget) (*equipment.Device, equipment.Code) {
	for i := range state.Devices {
		current := &state.Devices[i]
		if current.ID != target.Device.ID {
			continue
		}
		if current.Revision != target.Device.Revision || !current.Active ||
			equipment.PPConnection(*current) != equipment.PPConnection(target.Device) {
			return nil, equipment.Revision
		}
		for _, credential := range state.Credentials {
			if credential.Metadata.ID == current.CredentialID && credential.Metadata.Revision == target.Credential.Metadata.Revision {
				return current, equipment.OK
			}
		}
		return nil, equipment.Revision
	}
	return nil, equipment.Changed
}

type pulseReadingStore interface {
	SavePulseReading(context.Context, string, equipment.PPTarget, pulse.Reading) equipment.Code
	MarkPulseGap(context.Context, string, equipment.PPTarget, time.Time) equipment.Code
}

type pulseReadHealthStore interface {
	RecordPulseReadFailure(context.Context, string, equipment.PPTarget, pulse.ReadAttempt, pulse.State, pulse.Network) equipment.Code
	IsReadCredentialRefused(context.Context, string, string, uint64) bool
}

type liveReadFailure struct {
	profile string
	target  equipment.PPTarget
	started time.Time
	fault   pulse.ReadFault
}

func recordLiveReadFailure(ctx context.Context, store liveStore, ping *pulse.Collector, f liveReadFailure) {
	hs, ok := store.(pulseReadHealthStore)
	if !ok {
		return
	}
	now := time.Now().UTC()
	state, netState := pulse.Online, pulse.NetworkOK
	if ping != nil {
		if snap, valid := ping.Snapshot(f.profile, now); valid {
			netState = snap.Network
			if dev, exists := snap.Devices[f.target.Device.ID]; exists {
				state = dev.State
			}
		}
	}
	attempt := pulse.ReadAttempt{
		At:                 now,
		Fault:              f.fault,
		DurationMS:         max(int64(0), time.Since(f.started).Milliseconds()),
		CredentialRevision: f.target.Credential.Metadata.Revision,
	}
	// ignored: failure telemetry must not disrupt the live collector loop.
	_ = hs.RecordPulseReadFailure(ctx, f.profile, f.target, attempt, state, netState)
}

func (s *identityReadSession) prepareSessions(reading *pulse.Reading) {
	o := reading.Observation
	if o == nil {
		return
	}
	o.ID, o.DeviceID = uuid.NewString(), s.target.Device.ID
	o.Provenance.Installation, o.Provenance.Company = s.target.Installation, s.profile
	o.Provenance.DeviceID, o.Provenance.Revision = o.DeviceID, s.target.Device.Revision
	o.Provenance.Connection = equipment.PPConnection(s.target.Device)
	o.Provenance.CredentialRevision = s.target.Credential.Metadata.Revision
	o.Provenance.Started, o.Provenance.Ended = equipment.PPTime(reading.Started), equipment.PPTime(reading.At)
	sample := equipment.PPInterval{}
	if s.clock != nil {
		o.Provenance.Epoch = s.clock.Epoch
		sample = equipment.PPInterval{Known: true,
			Min: reading.Started.Sub(s.clock.Origin).Nanoseconds(),
			Max: reading.At.Sub(s.clock.Origin).Nanoseconds()}
	}
	o.Provenance.Automatic = true
	o.Provenance.Sample = sample
	for i := range o.Rows {
		r := &o.Rows[i]
		r.ID, r.Sample = uuid.NewSHA1(uuid.NameSpaceOID, []byte(o.DeviceID+"\x00"+pppoe.SessionKey(*r))).String(), sample
	}
	reading.Tunnels = stampPulseTunnels(o, reading.Tunnels)
	pppoe.CarryObservationContext(s.previousObservation, o)
	pppoe.AverageSessions(o.Rows, s.previous, reading.Tunnels)
}

func stampPulseTunnels(o *equipment.PPObservation, counters []equipment.PPTunnel) []equipment.PPTunnel {
	counts := pppoe.CountOnlinePPPLogins(o.Rows)
	byLogin := pppoe.IndexPPPInterfaceCounters(counters, counts)
	stamped := make([]equipment.PPTunnel, 0, len(byLogin))
	for _, row := range o.Rows {
		tunnel, ok := byLogin[row.Login]
		if !ok || counts[row.Login] != 1 || row.State == "OFFLINE" {
			continue
		}
		tunnel.ID = row.ID
		tunnel.Login, tunnel.Caller, tunnel.Address = row.Login, row.Caller, row.Address
		tunnel.Uptime, tunnel.RouterUptime, tunnel.Sample = row.Uptime, o.Provenance.RouterUptime, row.Sample
		stamped = append(stamped, tunnel)
	}
	return stamped
}

func (s *identityReadSession) publishReading(ctx context.Context, profile string, reading pulse.Reading) equipment.Code {
	if store, ok := s.inventory.store.(pulseReadingStore); ok {
		if code := store.SavePulseReading(ctx, profile, s.target, reading); code != equipment.OK {
			return code
		}
	}
	if reading.Observation != nil && s.inventory.follow != nil {
		sessions := []equipment.EnlaceSession{}
		for _, row := range reading.Observation.Rows {
			sessions = append(sessions, equipment.EnlaceSession{
				Concentrator: s.target.Device.ID, Observation: reading.Observation.ID, Row: row})
		}
		if code := s.inventory.follow(ctx, profile, sessions); code != equipment.OK {
			return code
		}
	}
	return equipment.OK
}
