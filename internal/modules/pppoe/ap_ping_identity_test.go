package pppoe

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

type apPingIdentityStore struct {
	inventory.Store
	equipment.EnlaceStore
	sessions []equipment.EnlaceSession
}

func (s *apPingIdentityStore) EnlaceSessions(context.Context, string) ([]equipment.EnlaceSession, Code) {
	return s.sessions, OK
}

func TestAPPingKeepsItsProvenDestinationAcrossNewSamples(t *testing.T) {
	now := time.Date(2026, 1, 10, 10, 0, 0, 0, time.UTC)
	row := PPRow{ID: "old-row", Address: "198.51.100.10", Login: "cliente-teste", Caller: "02:00:00:AA:00:01", State: "ONLINE"}
	store := &apPingIdentityStore{}
	svc := &Service{inv: &inventory.Service{Store: store, Now: func() time.Time { return now }}}
	initial := equipment.IdentityOfSession(row)
	in := PPInput{DeviceID: "concentrator", PingAP: "ap", ObservationID: "old", RowID: row.ID, Session: &initial}
	store.sessions = []equipment.EnlaceSession{{Concentrator: in.DeviceID, Observation: "new", Row: row}}
	store.sessions[0].Row.ID = "new-row"
	if code := svc.resolveAPPingSelection(context.Background(), "company", &in); code != OK ||
		in.ObservationID != "new" || in.RowID != "new-row" {
		t.Fatalf("unable to select current snapshot: %s", code)
	}
	job := &RunningJob{PPInput: in, ReadTarget: &PPReadTarget{Ping: &equipment.PPPingTarget{Row: row}}}
	reads := 0
	svc.APRegistration = func(_ context.Context, _, _ string, check func() Code) (*equipment.RadioReading, Code) {
		reads++
		return &equipment.RadioReading{
			At: equipment.PPTime(now), Compatible: true, Family: equipment.RadioRouterOSWirelessV6,
			Perspective: "AP", Clients: []equipment.RadioClient{{MAC: row.Caller}},
		}, check()
	}
	check := func() Code { return svc.checkAPPingSession(context.Background(), job) }
	store.sessions[0].Observation = "newer"
	if code := svc.verifyAPPingRegistration(context.Background(), job, check); code != OK || reads != 1 {
		t.Fatalf("current Registration should allow the ping exactly once: %s, %d", code, reads)
	}
	store.sessions[0].Row.Address = "198.51.100.20"
	if code := check(); code != equipment.CodePingSessionChanged {
		t.Fatalf("changed destination was not rejected: %s", code)
	}
}
