package radio

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"time"
)

func (s *Service) enlaceLinks(ctx context.Context, profile string, sessions []equipment.EnlaceSession) (map[string]RadioLink, Code) {
	store, ok := s.Store.(interface {
		PPPRadioLinks(context.Context, string, string) ([]RadioLink, Code)
	})
	if !ok {
		return nil, Unavailable
	}
	out := map[string]RadioLink{}
	read := map[string]bool{}
	for _, session := range sessions {
		if read[session.Concentrator] {
			continue
		}
		read[session.Concentrator] = true
		links, code := store.PPPRadioLinks(ctx, profile, session.Concentrator)
		if code != OK {
			return nil, code
		}
		for _, link := range links {
			out[enlaceKey(profile, link.Concentrator, link.Login)] = link
		}
	}
	return out, OK
}

// FollowEnlaceSessions preserves the pin and invalidates old readings by revision.
func (s *Service) FollowEnlaceSessions(ctx context.Context, profile string, sessions []equipment.EnlaceSession) Code {
	links, code := s.enlaceLinks(ctx, profile, sessions)
	if code != OK {
		return code
	}
	if len(links) == 0 {
		return OK
	}
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return code
	}
	return s.followEnlaceAddresses(ctx, profile, sessions, links, &state)
}

func (s *Service) followEnlaceAddresses(ctx context.Context, profile string, sessions []equipment.EnlaceSession,
	links map[string]RadioLink, state *State,
) Code {
	by, ambiguous := uniqueEnlaceSessions(profile, sessions)
	addresses := map[string]string{}
	for key, link := range links {
		d := device(state, link.CPE)
		session, exists := by[key]
		if !followsEnlaceAddress(d, link) || !exists || ambiguous[key] ||
			!currentMACAssociation(link, session.Row) || mismatchingCPESession(d.RadioSummary, link.MAC, session.Row) {
			continue
		}
		if ip, changed := equipment.FollowCPELogin(d.Address, link.MAC, session.Row); changed {
			addresses[d.ID] = ip
		}
	}
	if len(addresses) == 0 {
		return OK
	}
	if code := s.applyEnlaceAddresses(ctx, profile, *state, addresses); code != OK {
		return code
	}
	for i := range state.Devices {
		d := &state.Devices[i]
		if address, changed := addresses[d.ID]; changed {
			d.Address = address
			d.Revision++
		}
	}
	return OK
}

func followsEnlaceAddress(d *Device, link RadioLink) bool {
	if d == nil || !CollectionActive(*d) || d.CPELogin == nil || d.CPELogin.Login != link.Login {
		return false
	}
	return d.RadioSummary == nil || d.RadioSummary.NetworkMode != equipment.CPENetworkBridge
}
func uniqueEnlaceSessions(profile string, sessions []equipment.EnlaceSession) (map[string]equipment.EnlaceSession, map[string]bool) {
	by := map[string]equipment.EnlaceSession{}
	ambiguous := map[string]bool{}
	for _, session := range sessions {
		key := enlaceKey(profile, session.Concentrator, session.Row.Login)
		// ignored: only membership is used.
		if _, exists := by[key]; exists {
			ambiguous[key] = true
		}
		by[key] = session
	}
	return by, ambiguous
}
func (s *Service) applyEnlaceAddresses(ctx context.Context, profile string, state State, addresses map[string]string) Code {
	at := s.Now().UTC().Format(time.RFC3339Nano)
	return s.Store.UpdateEquipment(ctx, profile, func(current *State) Code {
		for _, old := range state.Devices {
			address, exists := addresses[old.ID]
			if !exists {
				continue
			}
			d := device(current, old.ID)
			if d == nil || d.Revision != old.Revision || d.CPELogin == nil || d.Fingerprint != old.Fingerprint {
				return Revision
			}
			current.PendingEvents = append(current.PendingEvents, equipment.EventRow{
				DeviceID: d.ID, Kind: equipment.EventCPEIPChanged, Started: at, Source: equipment.EventSourceCollector,
				Subject: fmt.Sprintf("IP mudou de %s para %s", d.Address, address), Before: d.Address, After: address,
			})
			d.Address = address
			d.Revision++
		}
		return OK
	})
}
