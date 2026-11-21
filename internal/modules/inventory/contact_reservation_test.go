package inventory

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestScheduledContactReservationReleasesAbortAndRetainsCurrentRefusal(t *testing.T) {
	now := time.Now()
	service := &Service{Now: func() time.Time { return now }, ContactAttempts: map[string]contactAttempt{}}
	device := Device{ID: "device", Active: true, CredentialID: "credential", Revision: 2, LastAttempt: &Attempt{
		Code: equipment.RadioCodeRemoteAuthFailed, DeviceRevision: 2, CredentialRevision: 3,
	}}
	finish, ok := service.reserveContact("company", device, 3)
	if !ok {
		t.Fatal("legacy refusal should be eligible")
	}
	if _, ok := service.reserveContact("company", device, 3); ok {
		t.Fatal("another scheduler reserved the same attempt")
	}
	finish(Cancelled, false)
	finish, ok = service.reserveContact("company", device, 3)
	if !ok {
		t.Fatal("aborted attempt should leave the policy retry available")
	}
	finish(equipment.RadioCodeRemoteAuthFailed, true)
	now = now.Add(time.Hour)
	if service.AutomaticContactDue("company", device, 3, now) {
		t.Fatal("current refusal must block retry even when the old attempt is still persisted")
	}
	if !service.AutomaticContactDue("company", device, 4, now) {
		t.Fatal("changed credential should allow a new attempt")
	}
}
