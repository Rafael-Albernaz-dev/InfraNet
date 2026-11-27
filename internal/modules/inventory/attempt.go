package inventory

import (
	"context"
	"infradesktop/internal/modules/foundation"
	"time"
)

// RecordAttempt keeps a finished connection outcome durable for the automatic
// refresh gate. A credential swapped during the job never inherits the outcome.
func (s *Service) RecordAttempt(ctx context.Context, profile string, device Device, credential uint64, jobID string, code Code) {
	at := s.Now().UTC().Format(time.RFC3339Nano)
	// Each write try has 2 s (stretched only under -race); a slow disk retries it.
	// ignored: the attempt is advisory; a lost write only delays the refresh gate.
	_ = s.PersistWithRetry(2*time.Second*foundation.RaceScale, func(persistCtx context.Context) Code {
		return s.Store.UpdateEquipment(persistCtx, profile, func(state *State) Code {
			target := DeviceByID(state, device.ID)
			cr := CredentialByID(state, device.CredentialID)
			if currentAttemptTarget(target, device, cr, credential) {
				target.LastAttempt = &Attempt{JobID: jobID, State: jobStateForCode(code), Code: code, At: at,
					DeviceRevision: target.Revision, CredentialRevision: credential, AuthPolicy: SSHAuthPolicy}
			}
			return OK
		})
	})
}

func currentAttemptTarget(target *Device, expected Device, cr *SealedCredential, revision uint64) bool {
	if target == nil || !CollectionActive(*target) || cr == nil || cr.Metadata.Revision != revision ||
		target.CredentialID != expected.CredentialID || !sameDeviceEndpoint(*target, expected) {
		return false
	}
	if target.Revision == expected.Revision {
		return true
	}
	pin := target.TrustAcceptance
	return target.Revision == expected.Revision+1 && expected.Fingerprint == "" &&
		pin != nil && pin.Mode == "automatic-tofu" && pin.Revision == expected.Revision
}
