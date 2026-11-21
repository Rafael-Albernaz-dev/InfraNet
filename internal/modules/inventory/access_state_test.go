package inventory

import (
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
	"testing"
)

func TestAccessStatusPreservesOfflineAndClearsAfterSuccessfulReading(t *testing.T) {
	failedAt := "2026-11-21T14:00:00Z"
	d := Device{
		Active: true, Revision: 3,
		Pulse: &equipment.PulseStatus{State: string(pulse.Online)},
		LastAttempt: &Attempt{Code: equipment.RadioCodeRemoteAuthFailed, At: failedAt,
			DeviceRevision: 3, CredentialRevision: 2},
	}
	d.AccessFailure = deviceAccessFailure(d, 2)
	if d.AccessFailure == nil || d.AccessFailure.Code != equipment.RadioCodeRemoteAuthFailed ||
		!pulseMatches(d, equipment.DeviceStateNoAccess) {
		t.Fatalf("missing access refusal: %+v", d.AccessFailure)
	}
	d.Pulse.State = string(pulse.Offline)
	if !pulseMatches(d, string(pulse.Offline)) || pulseMatches(d, equipment.DeviceStateNoAccess) {
		t.Fatal("reachability failure must take priority")
	}
	d.Pulse.State = string(pulse.Online)
	d.Live = &equipment.LiveReading{At: "2026-11-21T14:01:00Z"}
	d.AccessFailure = deviceAccessFailure(d, 2)
	if d.AccessFailure != nil || !pulseMatches(d, string(pulse.Online)) {
		t.Fatalf("successful reading did not clear refusal: %+v", d.AccessFailure)
	}
}
