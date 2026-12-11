package radio

import (
	"infradesktop/internal/modules/equipment"
)

func (s *Service) prepareMACEnlaceWork(profile string, session equipment.EnlaceSession, readings enlaceMACReadings) (enlaceWork, bool) {
	match := readings.match(session.Row.Caller, s.Now())
	view := equipment.EnlaceView{State: "unlinked", Login: session.Row.Login, Address: session.Row.Address,
		MAC: session.Row.Caller, Interface: enlaceInterface(session.Row)}
	switch match.State {
	case EnlaceFound:
		view.State = "suggested"
		view.StationObservedAt = match.Choices[0].At
	case EnlaceTwo:
		view.State = string(EnlaceTwo)
	}
	for _, choice := range match.Choices {
		view.Choices = append(view.Choices, equipment.EnlaceChoice{AP: choice.AP, Signal: choice.Signal})
	}
	s.setEnlaceView(enlaceKey(profile, session.Concentrator, session.Row.Login), view)
	if len(match.Choices) == 0 {
		return enlaceWork{}, false
	}
	return enlaceWork{session: session, mac: &readings}, true
}
