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
	v.Link = nil
	if len(links) == 1 && row.Duplicates <= 1 && confirmedLocalLink(links[0]) && currentMACAssociation(links[0], row) {
		link := links[0]
		v.Link = &link
		if row.State != "OFFLINE" {
			v.State = "ready"
		}
		if d := device(&state, link.CPE); d != nil && mismatchingCPESession(d.RadioSummary, link.MAC, row) {
			v.State = "incompatible"
		}
	}
	if v.Link == nil && v.State == "ready" {
		v.State = "mounting"
	}
	ap, mac := enlaceStationTarget(*v, row)
	v.Station = savedEnlaceStation(ctx, store, profile, ap, mac)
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

func savedEnlaceStation(ctx context.Context, store RadioStore, profile, ap, mac string) *RadioClient {
	if ap == "" || mac == "" {
		return nil
	}
	// ignored: this projection does not use AP display preferences.
	r, _, code := store.RadioCurrent(ctx, profile, ap)
	if code != OK || r == nil || !r.Compatible {
		return nil
	}
	var match *RadioClient
	for i := range r.Clients {
		client := &r.Clients[i]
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
