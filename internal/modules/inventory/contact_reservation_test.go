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

func TestLinkedCPECanRetryAnUnreachableDeviceAfterTenMinutes(t *testing.T) {
	now := time.Now()
	s := &Service{Now: func() time.Time { return now }, ContactAttempts: map[string]contactAttempt{}}
	d := Device{ID: "cpe", Role: equipment.RoleCPE, CPELogin: &equipment.CPELogin{},
		Active: true, CredentialID: "credential", Revision: 2}
	finish, ok := s.reserveContact("company", d, 3)
	if !ok {
		t.Fatal("initial attempt unavailable")
	}
	finish(equipment.RadioCodeCPEUnreachable, true)
	d.LastAttempt = &Attempt{At: PPTime(now), Code: equipment.RadioCodeCPEUnreachable,
		DeviceRevision: d.Revision, CredentialRevision: 3, AuthPolicy: SSHAuthPolicy}
	now = now.Add(10*time.Minute - time.Nanosecond)
	if BasicContactDue(d, 3, now) {
		t.Fatal("retry became due before ten minutes")
	}
	if _, ok = s.reserveContact("company", d, 3); ok {
		t.Fatal("reservation allowed an early retry")
	}
	now = now.Add(time.Nanosecond)
	if !BasicContactDue(d, 3, now) {
		t.Fatal("retry did not become due after ten minutes")
	}
	finish, ok = s.reserveContact("company", d, 3)
	if !ok {
		t.Fatal("the same credential could not be retried")
	}
	defer finish(OK, true)
	if _, ok = s.reserveContact("company", d, 3); ok {
		t.Fatal("multiple retries reserved concurrently")
	}
}
