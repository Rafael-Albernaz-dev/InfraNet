package radio

import (
	"time"

	"infradesktop/internal/modules/equipment"
)

type apRegistrationMode struct {
	deviceRevision, credentialRevision uint64
	at                                 time.Time
	code                               Code
}

func (s *Service) publishAPRegistrationMode(profile string, d Device, credential uint64, code Code, guard func() Code) {
	switch code {
	case OK, equipment.APRegistrationStationMode, RadioCodeUnsupported:
	default:
		return
	}
	if guard() != OK {
		return
	}
	now := s.Now()
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.registrationModes == nil {
		s.registrationModes = make(map[string]apRegistrationMode)
	}
	for key, previous := range s.registrationModes {
		if now.Sub(previous.at) > 2*EnlaceMACMaxAge {
			delete(s.registrationModes, key)
		}
	}
	s.registrationModes[profile+"|"+d.ID] = apRegistrationMode{d.Revision, credential, now, code}
}

func (s *Service) apRegistrationMode(profile string, d Device, credential uint64) Code {
	s.Mu.Lock()
	mode := s.registrationModes[profile+"|"+d.ID]
	s.Mu.Unlock()
	if mode.deviceRevision != d.Revision || mode.credentialRevision != credential ||
		s.Now().Sub(mode.at) > 2*EnlaceMACMaxAge {
		return ""
	}
	return mode.code
}
