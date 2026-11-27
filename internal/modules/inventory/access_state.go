package inventory

import (
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"time"
)

func inventoryDeviceState(d Device) string {
	if d.AccessFailure != nil && d.AccessFailure.Code == equipment.RadioCodeCPESearching {
		return equipment.DeviceStateSearching
	}
	if d.Pulse.State == string(pulse.Online) && d.AccessFailure != nil {
		return equipment.DeviceStateNoAccess
	}
	return d.Pulse.State
}

func deviceAccessFailure(d Device, credential uint64) *equipment.AccessFailure {
	if !CollectionActive(d) {
		return nil
	}
	attempt := currentAccessAttempt(d, credential)
	var live *equipment.AccessFailure
	if d.Live != nil {
		live = liveAccessAttempt(*d.Live)
	}
	if live != nil && (attempt == nil || live.At == "" || laterAccessTime(live.At, attempt.At)) {
		attempt = live
	}
	if attempt == nil || !accessFailureCode(attempt.Code) || savedAccessReadingIsLater(d, attempt.At) {
		return nil
	}
	return attempt
}

func savedAccessReadingIsLater(d Device, at string) bool {
	if at == "" {
		return false
	}
	date := []string{d.MonitoringAt}
	if d.RadioSummary != nil {
		date = append(date, d.RadioSummary.At)
	}
	if d.Result != nil {
		date = append(date, d.Result.At)
	}
	for _, candidate := range date {
		if candidate != at && laterAccessTime(candidate, at) {
			return true
		}
	}
	return false
}

func currentAccessAttempt(d Device, credential uint64) *equipment.AccessFailure {
	a := d.LastAttempt
	if a == nil || (a.DeviceRevision != 0 && a.DeviceRevision != d.Revision) ||
		(a.CredentialRevision != 0 && a.CredentialRevision != credential) {
		return nil
	}
	return &equipment.AccessFailure{Code: a.Code, At: a.At, IdentityMismatch: a.IdentityMismatch}
}

func liveAccessAttempt(live equipment.LiveReading) *equipment.AccessFailure {
	switch pulse.ReadFault(live.Fault) {
	case pulse.ReadRefused:
		return &equipment.AccessFailure{Code: equipment.RadioCodeRemoteAuthFailed, At: live.FaultAt}
	case pulse.ReadKeyChanged:
		return &equipment.AccessFailure{Code: equipment.TrustChanged, At: live.FaultAt}
	case pulse.ReadNegotiationFailed:
		return &equipment.AccessFailure{Code: equipment.RadioCodeSSHNegotiationFailed, At: live.FaultAt}
	case pulse.ReadAuthMethodUnsupported:
		return &equipment.AccessFailure{Code: equipment.RadioCodeSSHAuthMethodUnsupported, At: live.FaultAt}
	case pulse.ReadOK:
		if live.At != "" {
			return &equipment.AccessFailure{Code: equipment.OK, At: live.At}
		}
	}
	return nil
}

func laterAccessTime(a, b string) bool {
	first, firstErr := time.Parse(time.RFC3339Nano, a)
	second, secondErr := time.Parse(time.RFC3339Nano, b)
	return firstErr == nil && (secondErr != nil || !first.Before(second))
}

func accessFailureCode(code equipment.Code) bool {
	switch code {
	case equipment.RadioCodeRemoteAuthFailed, equipment.TrustChanged, equipment.RadioCodeCPESearching,
		equipment.RadioCodeSSHNegotiationFailed, equipment.RadioCodeSSHAuthMethodUnsupported:
		return true
	default:
		return false
	}
}
