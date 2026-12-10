package equipment

import (
	"context"
	"time"
)

const (
	APRegistrationTimeout     Code = "AP_REGISTRATION_TIMEOUT"
	APRegistrationUnreachable Code = "AP_REGISTRATION_UNREACHABLE"
	APRegistrationFailed      Code = "AP_REGISTRATION_FAILED"
	APRegistrationAuthFailed  Code = "AP_REGISTRATION_AUTH_FAILED"
	APRegistrationStationMode Code = "AP_REGISTRATION_STATION_MODE"
)

type RadioRegistrationStore interface {
	SaveAPRegistration(context.Context, string, Device, uint64, *RadioReading) (*RadioReading, Code)
}

type RadioRegistrationRemote interface {
	ReadRadioRegistration(ctx context.Context, device Device, user, secret string, check func() Code) (*RadioReading, Code)
}

func IsAPRegistration(r *RadioReading) bool {
	return r != nil && r.Perspective == "AP" && r.Family == RadioRouterOSWirelessV6
}

func FreshAPRegistration(r *RadioReading, now time.Time) bool {
	if !IsAPRegistration(r) || !r.Compatible {
		return false
	}
	return APRegistrationTimeFresh(APRegistrationAt(r), now)
}

func APRegistrationTimeFresh(value string, now time.Time) bool {
	at, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && !now.Before(at) && now.Sub(at) < 5*time.Minute
}

func APRegistrationAt(r *RadioReading) string {
	if r.RegistrationAt != "" {
		return r.RegistrationAt
	}
	return r.At
}

func APRegistrationFailure(code Code) Code {
	switch code {
	case RadioCodeDeadlineExceeded:
		return APRegistrationTimeout
	case RadioCodeConnectFailed, RadioCodeSSHConnectionLost:
		return APRegistrationUnreachable
	case RadioCodeRemoteAuthFailed, RadioCodeRemotePermissionDenied:
		return APRegistrationAuthFailed
	case APRegistrationStationMode:
		return APRegistrationStationMode
	case Cancelled, Changed, Revision, TrustRequired, TrustChanged, CodePingSessionChanged:
		return code
	default:
		return APRegistrationFailed
	}
}
