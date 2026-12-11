package radio

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"time"
)

func (s *Service) enlaceAP(ctx context.Context, profile, id string, active func() bool, reading func()) APSeen {
	failed := APSeen{AP: id, Failed: true}
	state, code := s.ContactDevice(ctx, profile, id)
	if code != OK {
		return failed
	}
	d := device(&state, id)
	if !validEnlaceAP(d) {
		return failed
	}
	cr := credential(&state, d.CredentialID)
	if cr == nil {
		return failed
	}
	stamp := fmt.Sprintf("%s|%d|%d", PPConnection(*d), d.Revision, cr.Metadata.Revision)
	if cached, ok := s.cachedEnlaceAP(ctx, profile, id, stamp); ok {
		return cached
	}
	d, code = s.prepareEnlaceAP(ctx, profile, *d, active)
	if code != OK {
		return failed
	}
	reading()
	seen := s.readEnlaceAP(ctx, profile, *d, active)
	s.cacheEnlaceAP(profile, id, stamp, seen, s.Now())
	return seen
}
func validEnlaceAP(d *Device) bool {
	return d != nil && CollectionActive(*d) && d.Role == RoleAP
}
func (s *Service) prepareEnlaceAP(ctx context.Context, profile string, d Device, active func() bool) (*Device, Code) {
	if d.Fingerprint == "" {
		if code := s.BasicContact(ctx, profile, d, active); code != OK {
			return nil, code
		}
	}
	state, code := s.ContactDevice(ctx, profile, d.ID)
	if code != OK {
		return nil, code
	}
	current := device(&state, d.ID)
	if !validEnlaceAP(current) || current.Fingerprint == "" {
		return nil, TrustRequired
	}
	return current, OK
}
func (s *Service) cachedEnlaceAP(ctx context.Context, profile, id, stamp string) (APSeen, bool) {
	store, ok := s.Store.(RadioStore)
	if !ok {
		return s.memoryEnlaceAP(profile, id, stamp)
	}
	// ignored: only the compatible reading is needed, not its saved profile.
	reading, _, code := store.RadioCurrent(ctx, profile, id)
	if code != OK || reading == nil || !reading.Compatible {
		return s.memoryEnlaceAP(profile, id, stamp)
	}
	if reading.Perspective == "CPE" {
		return APSeen{AP: id, Failed: true}, true
	}
	at, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(reading))
	if err != nil || !freshEnlaceAP(at, s.Now()) {
		return s.memoryEnlaceAP(profile, id, stamp)
	}
	seen := seenRadioAP(id, reading)
	s.cacheEnlaceAP(profile, id, stamp, seen, at)
	return seen, true
}
func (s *Service) memoryEnlaceAP(profile, ap, stamp string) (APSeen, bool) {
	s.enlaceMu.Lock()
	defer s.enlaceMu.Unlock()
	cached, exists := s.enlaceCache[profile+"|"+ap]
	return cached.seen, exists && cached.stamp == stamp && freshEnlaceAP(cached.at, s.Now())
}

func seenRadioAP(id string, r *RadioReading) APSeen {
	seen := APSeen{AP: id, At: equipment.APRegistrationAt(r), Failed: r.Perspective == "CPE"}
	if seen.Failed {
		return seen
	}
	for _, c := range r.Clients {
		signal := ""
		for _, m := range c.Metrics {
			if m.Name == "signal" || m.Unit == "dBm" {
				signal = fmt.Sprintf("%g %s", m.Value, m.Unit)
				break
			}
		}
		seen.Clients = append(seen.Clients, APClient{c.MAC, signal, c.Interface, c.BSSID})
	}
	return seen
}
func (s *Service) cacheEnlaceAP(profile, id, stamp string, seen APSeen, at time.Time) {
	s.enlaceMu.Lock()
	defer s.enlaceMu.Unlock()
	s.enlaceCache[profile+"|"+id] = enlaceAPCache{seen, stamp, at}
}
