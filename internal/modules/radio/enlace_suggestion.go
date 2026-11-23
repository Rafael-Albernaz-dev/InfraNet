package radio

import (
	"context"
	"infradesktop/internal/modules/equipment"
)

const enlaceSuggestionReadLimit = 4

type enlaceSuggestions struct {
	byConcentrator map[string][]string
	sampled        map[string]APSeen
	loaded         bool
	examined       int
}

func newEnlaceSuggestions(bindings []equipment.InterfaceAPs) *enlaceSuggestions {
	s := &enlaceSuggestions{byConcentrator: map[string][]string{}, sampled: map[string]APSeen{}}
	unique := map[[2]string]bool{}
	for _, binding := range bindings {
		for _, ap := range binding.APs {
			key := [2]string{binding.Concentrator, ap}
			if !unique[key] {
				s.byConcentrator[binding.Concentrator] = append(s.byConcentrator[binding.Concentrator], ap)
				unique[key] = true
			}
		}
	}
	return s
}

func (s *Service) suggestSessionAP(ctx context.Context, profile string, session equipment.EnlaceSession,
	round *enlaceSuggestions, active func() bool) {
	iface := enlaceInterface(session.Row)
	mac, valid := RadioMAC(session.Row.Caller)
	aps := round.byConcentrator[session.Concentrator]
	if !valid || iface == "" || len(aps) == 0 || round.examined >= enlaceSuggestionReadLimit || !active() {
		return
	}
	key := enlaceKey(profile, session.Concentrator, session.Row.Login)
	s.enlaceMu.Lock()
	last := s.enlaceViews[key]
	s.enlaceMu.Unlock()
	if last.MAC == mac && last.Interface == iface && last.State != "mounting" {
		return
	}
	if !s.loadEnlaceSuggestionSamples(ctx, profile, round) {
		return
	}
	round.examined++
	var seen []APSeen
	for _, ap := range aps {
		if reading, available := round.sampled[ap]; available {
			seen = append(seen, reading)
		}
	}
	result := EnlaceMatch(mac, seen)
	view := equipment.EnlaceView{State: "unlinked", MAC: mac, Login: session.Row.Login,
		Address: session.Row.Address, Interface: iface}
	if result.State == EnlaceFound {
		choice := result.Choices[0]
		view.State = "suggested"
		view.Choices = []equipment.EnlaceChoice{{AP: choice.AP, Signal: choice.Signal}}
	}
	s.setEnlaceView(key, view)
}

func (s *Service) loadEnlaceSuggestionSamples(ctx context.Context, profile string, round *enlaceSuggestions) bool {
	if round.loaded {
		return true
	}
	store, ok := s.Store.(RadioStore)
	if !ok {
		return false
	}
	readings, code := store.RadioAPReadings(ctx, profile)
	if code != OK {
		return false
	}
	for i := range readings {
		reading := &readings[i]
		round.sampled[reading.DeviceID] = seenRadioAP(reading.DeviceID, reading)
	}
	round.loaded = true
	return true
}
