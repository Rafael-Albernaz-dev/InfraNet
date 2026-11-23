package routerssh

import (
	"context"
	"log"

	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
)

func (a Adapter) ReadRadioRegistration(ctx context.Context, d equipment.Device, user, secret string,
	check func() equipment.Code,
) (reading *equipment.RadioReading, code equipment.Code) {
	var text string
	var seconds float64
	defer func() { logRegistrationRead(d.ID, seconds, len(text), code) }()
	if d.Role != equipment.RoleAP {
		return nil, equipment.Invalid
	}
	session, code := a.openRadioTarget(ctx, radioOpenTarget{
		device: d, user: user, secret: secret, family: equipment.RadioRouterOSWirelessV6, check: check,
	})
	secret = ""
	if code != equipment.OK {
		return nil, code
	}
	defer session.Close()
	text, seconds, code = session.run(radioparse.RadioRegistrationCommand)
	if code != equipment.OK {
		return nil, code
	}
	reading, code = radioparse.ParseRadioRegistration(text)
	if code == equipment.OK {
		reading.CommandSeconds = seconds
	}
	return reading, code
}

func logRegistrationRead(device string, seconds float64, size int, code equipment.Code) {
	log.Printf("routerssh radio event=registration_read device=%s command_ms=%.0f bytes=%d code=%s",
		device, seconds*1000, size, code)
}
