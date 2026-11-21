package routerssh

import (
	"context"
	"strings"

	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
)

// A candidate connection uses its temporary pin and is closed after the read.
// It never enters the shared connection registry or the HTTP fallback.
func (Adapter) ReadCPEKeyCandidate(ctx context.Context, d equipment.Device, user, secret string,
	guard func() equipment.Code) (*equipment.RadioReading, equipment.Code) {
	if d.Role != equipment.RoleCPE || d.Fingerprint == "" {
		return nil, equipment.Invalid
	}
	session, code := openRadioSession(ctx, radioOpenTarget{
		device: d, user: user, secret: secret, check: guard, family: equipment.RadioStandalone,
	})
	secret = ""
	if code != equipment.OK {
		return nil, code
	}
	defer session.Close()
	if strings.HasPrefix(session.serverVersion, "SSH-2.0-ROSSSH") {
		return session.identifyRouterOS()
	}
	return session.readCandidateStation()
}

func (r *radioSession) readCandidateStation() (*equipment.RadioReading, equipment.Code) {
	const command = `if command -v mca-status >/dev/null 2>&1; then mca-status; fi`
	// ignored: elapsed time is not needed for the identity proof.
	text, _, code := r.run(command)
	if code != equipment.OK {
		return nil, code
	}
	if text == "" {
		return r.identifyWOM()
	}
	reading, valid := radioparse.IdentifyAirOS(text)
	if !valid || reading.WirelessMAC == "" || reading.Mode != "sta" {
		return nil, equipment.Partial
	}
	return reading, equipment.OK
}
