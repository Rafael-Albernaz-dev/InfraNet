package radio

import (
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

type apStationSignalReader interface {
	APStationSignals(string, []equipment.APStation, time.Time) []equipment.APStationSignal
}

func (s *Service) apStationSignals(q Command, in RadioInput, v *RadioView) Code {
	if len(in.Stations) == 0 || len(in.Stations) > 100 {
		return Invalid
	}
	for _, station := range in.Stations {
		if !access.ValidCompanyID(station.AP) || !station.Valid() {
			return Invalid
		}
	}
	if source, ok := s.Live.(apStationSignalReader); ok {
		v.StationSignals = source.APStationSignals(q.Scope.Profile, in.Stations, s.Now())
	}
	if v.StationSignals == nil {
		return Unavailable
	}
	return OK
}
