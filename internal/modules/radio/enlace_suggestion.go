package radio

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"time"
)

const EnlaceMACMaxAge = equipment.EnlaceMACMaxAge
const LinkOriginMAC = equipment.LinkOriginMAC

type APSighting struct {
	Seen APSeen
	At   time.Time
}

func EnlaceByMAC(caller string, sightings []APSighting, now time.Time) EnlaceResult {
	latest := map[string]APSighting{}
	var order []string
	for _, item := range sightings {
		ap := item.Seen.AP
		if ap == "" || !freshEnlaceMAC(item.At, now) {
			continue
		}
		previous, exists := latest[ap]
		if !exists {
			order = append(order, ap)
		}
		if !exists || item.At.After(previous.At) {
			latest[ap] = item
		}
	}
	recent := make([]APSeen, 0, len(order))
	for _, ap := range order {
		item := latest[ap]
		item.Seen.At = PPTime(item.At)
		recent = append(recent, item.Seen)
	}
	return EnlaceMatch(caller, recent)
}

func freshEnlaceMAC(at, now time.Time) bool {
	return !at.IsZero() && !now.Before(at) && now.Sub(at) <= EnlaceMACMaxAge
}

type VLANSighting struct {
	Concentrator, Interface, Login, AP string
}

func SuggestInterfaceAPs(sightings []VLANSighting) map[string]string {
	out := map[string]string{}
	for key, suggestion := range vlanSuggestions(sightings) {
		out[key] = suggestion.AP
	}
	return out
}

func vlanSuggestions(sightings []VLANSighting) map[string]equipment.VLANSuggestion {
	logins := map[string]map[string]bool{}
	aps := map[string]map[string]bool{}
	for _, item := range sightings {
		if item.Concentrator == "" || item.Interface == "" || item.Login == "" || item.AP == "" {
			continue
		}
		key := item.Concentrator + "|" + item.Interface
		if logins[key] == nil {
			logins[key], aps[key] = map[string]bool{}, map[string]bool{}
		}
		logins[key][item.Login], aps[key][item.AP] = true, true
	}
	out := map[string]equipment.VLANSuggestion{}
	for key, list := range aps {
		if len(list) == 1 && len(logins[key]) >= 3 {
			for ap := range list {
				out[key] = equipment.VLANSuggestion{AP: ap, Count: len(logins[key])}
			}
		}
	}
	return out
}

type enlaceMACReadings struct {
	byMAC map[string][]APSighting
	byAP  map[string]*RadioReading
}

func (s *Service) loadEnlaceMACReadings(ctx context.Context, profile string) (enlaceMACReadings, Code) {
	out := enlaceMACReadings{byMAC: map[string][]APSighting{}, byAP: map[string]*RadioReading{}}
	store, ok := s.Store.(RadioStore)
	if !ok {
		return out, OK
	}
	readings, code := store.RadioAPReadings(ctx, profile)
	if code != OK {
		return out, code
	}
	now := s.Now()
	for i := range readings {
		r := &readings[i]
		at, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(r))
		if err == nil && freshEnlaceMAC(at, now) && equipment.IsAPRegistration(r) && r.Compatible {
			out.add(r, at)
		}
	}
	return out, OK
}

func (r enlaceMACReadings) add(reading *RadioReading, at time.Time) {
	ap := reading.DeviceID
	r.byAP[ap] = reading
	seen := seenRadioAP(ap, reading)
	clients := map[string][]APClient{}
	for _, c := range seen.Clients {
		if mac, valid := RadioMAC(c.MAC); valid {
			clients[mac] = append(clients[mac], c)
		}
	}
	for mac, matches := range clients {
		r.byMAC[mac] = append(r.byMAC[mac], APSighting{At: at, Seen: APSeen{AP: ap, Clients: matches}})
	}
}

func (r enlaceMACReadings) match(caller string, now time.Time) EnlaceResult {
	// ignored: invalid MACs have no entry and EnlaceByMAC returns EnlaceNone.
	mac, _ := RadioMAC(caller)
	return EnlaceByMAC(caller, r.byMAC[mac], now)
}

func enlaceVLANSuggestions(sessions []equipment.EnlaceSession, readings enlaceMACReadings,
	now time.Time,
) map[string]equipment.VLANSuggestion {
	var sightings []VLANSighting
	online := make(map[string][]equipment.EnlaceSession)
	for _, session := range sessions {
		if mac, valid := RadioMAC(session.Row.Caller); valid && session.Row.State == "ONLINE" {
			online[mac] = append(online[mac], session)
		}
	}
	for mac, rows := range online {
		session, unique := equipment.LoginByCaller(mac, rows)
		if !unique {
			continue
		}
		row := session.Row
		for _, choice := range readings.match(mac, now).Choices {
			sightings = append(sightings, VLANSighting{session.Concentrator, enlaceInterface(row), row.Login, choice.AP})
		}
	}
	return vlanSuggestions(sightings)
}

func (s *Service) saveVLANSuggestions(profile string, suggestions map[string]equipment.VLANSuggestion, devices map[string]Device) {
	for key, suggestion := range suggestions {
		suggestion.Name = devices[suggestion.AP].Name
		suggestions[key] = suggestion
	}
	s.enlaceMu.Lock()
	defer s.enlaceMu.Unlock()
	s.enlaceVLAN[profile] = suggestions
}
