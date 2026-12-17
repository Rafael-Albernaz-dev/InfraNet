package radio

import (
	"context"

	"infradesktop/internal/modules/equipment"
)

func (s *Service) enrichEnlaceView(ctx context.Context, profile, concentrator string, row PPRow, v *equipment.EnlaceView) Code {
	store, ok := s.Store.(RadioStore)
	if !ok {
		return OK
	}
	state, code := s.Store.ReadEquipment(ctx, profile)
	if code != OK {
		return code
	}
	v.Choices = append([]equipment.EnlaceChoice{}, v.Choices...)
	for i := range v.Choices {
		if d := device(&state, v.Choices[i].AP); d != nil {
			v.Choices[i].Name = d.Name
		}
	}
	links, code := store.RadioLinks(ctx, profile, concentrator, row.Login)
	if code != OK {
		return code
	}
	applyEnlaceAssociation(v, links, row, &state)
	ap, mac := enlaceStationTarget(*v, row)
	s.enrichEnlaceStation(ctx, profile, v, ap, mac)
	return OK
}

func enlaceStationTarget(v equipment.EnlaceView, row PPRow) (string, string) {
	if v.Link != nil {
		return v.Link.AP, v.Link.MAC
	}
	if len(v.Choices) == 1 {
		return v.Choices[0].AP, row.Caller
	}
	return "", ""
}

func (s *Service) enrichEnlaceStation(ctx context.Context, profile string, v *equipment.EnlaceView, ap, mac string) {
	resetEnlaceStation(v)
	if ap == "" || mac == "" || v.State == "offline" {
		return
	}
	store, ok := s.Store.(RadioStore)
	if !ok {
		return
	}
	// ignored: this projection does not use AP display preferences.
	reading, _, code := store.RadioCurrent(ctx, profile, ap)
	if code == OK {
		setSavedEnlaceStation(v, reading, mac)
	}
	station := equipment.APStation{AP: ap, MAC: mac}
	if v.Link != nil {
		station.Interface, station.BSSID = v.Link.Interface, v.Link.BSSID
	} else if v.Station != nil {
		station.Interface, station.BSSID = v.Station.Interface, v.Station.BSSID
	}
	if !station.Valid() {
		return
	}
	saved := station.Signal(reading)
	v.StationSignal = &saved
	if source, ok := s.Live.(apStationSignalReader); ok {
		samples := source.APStationSignals(profile, []equipment.APStation{station}, s.Now())
		if len(samples) == 1 {
			v.LiveStationSignal = &samples[0]
		}
	}
}

func resetEnlaceStation(v *equipment.EnlaceView) {
	v.Station, v.StationSignal, v.LiveStationSignal = nil, nil, nil
	if v.Link != nil || len(v.Choices) != 1 || v.State == "offline" {
		v.StationObservedAt = ""
	}
}

func setSavedEnlaceStation(v *equipment.EnlaceView, reading *RadioReading, mac string) {
	if reading == nil || !reading.Compatible {
		return
	}
	v.Station = enlaceStationByMAC(reading, mac)
	if v.Station != nil && v.StationObservedAt == "" {
		v.StationObservedAt = equipment.APRegistrationAt(reading)
	}
}

func enlaceStationByMAC(reading *RadioReading, mac string) *RadioClient {
	var match *RadioClient
	for i := range reading.Clients {
		client := &reading.Clients[i]
		if !equipment.AutoTrustConfirmed(mac, client.MAC) {
			continue
		}
		if match != nil {
			return nil
		}
		match = client
	}
	return match
}

func changedAntenna(link RadioLink, row PPRow) bool {
	old, ok := RadioMAC(link.MAC)
	caller, valid := RadioMAC(row.Caller)
	return row.State == "ONLINE" && row.Duplicates <= 1 && ok && valid && old != caller
}

func applyEnlaceAssociation(v *equipment.EnlaceView, links []RadioLink, row PPRow, state *State) {
	v.Link = nil
	if len(links) == 1 && row.Duplicates <= 1 && confirmedLocalLink(links[0]) && currentMACAssociation(links[0], row) {
		link := links[0]
		v.Link = &link
		if row.State != "OFFLINE" {
			v.State = "ready"
		}
		if d := device(state, link.CPE); d != nil && mismatchingCPESession(d.RadioSummary, link.MAC, row) {
			v.State = "incompatible"
		}
	}
	if len(links) == 1 && changedAntenna(links[0], row) {
		v.State, v.Reason = "failed", string(equipment.RadioCodeAntennaChanged)
	}
	if v.Link == nil && v.State == "ready" {
		v.State = "mounting"
	}
}
