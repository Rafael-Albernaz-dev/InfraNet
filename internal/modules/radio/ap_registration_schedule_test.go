package radio

import (
	"context"
	"reflect"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

type scheduledRegistrationStore struct {
	apRegistrationJobStore
	RadioStore
	readings map[string]*RadioReading
	saved    []string
}

func (s *scheduledRegistrationStore) RadioCurrent(_ context.Context, _, id string) (*RadioReading, *RadioProfile, Code) {
	return s.readings[id], nil, OK
}

func (s *scheduledRegistrationStore) SaveAPRegistration(
	_ context.Context, _ string, d Device, _ uint64, r *RadioReading,
) (*RadioReading, Code) {
	s.readings[d.ID] = r
	s.saved = append(s.saved, d.ID)
	return r, OK
}

type scheduledRegistrationRemote struct {
	Remote
	calls   []string
	station bool
}

func (r *scheduledRegistrationRemote) ReadRadioRegistration(
	ctx context.Context, d Device, user, secret string, check func() Code,
) (*RadioReading, Code) {
	r.calls = append(r.calls, d.ID)
	if r.station {
		return nil, equipment.APRegistrationStationMode
	}
	if d.ID == "timeout" {
		return nil, equipment.RadioCodeDeadlineExceeded
	}
	return (apRegistrationJobRemote{}).ReadRadioRegistration(ctx, d, user, secret, check)
}

func TestScheduledRegistrationSkipsRecentRefusedChangedAndBusyAPs(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	addresses := map[string]string{
		"fresh": "192.0.2.1", "timeout": "192.0.2.2", "refused": "192.0.2.3",
		"changed": "192.0.2.4", "busy": "192.0.2.5", "old": "192.0.2.6",
	}
	ap := func(id string) Device {
		return Device{ID: id, Address: addresses[id], Port: 22, Active: true, Role: RoleAP,
			Fingerprint: "pin", CredentialID: "credential", Revision: 2}
	}
	refused, changed := ap("refused"), ap("changed")
	refused.LastAttempt = &Attempt{Code: RadioCodeRemoteAuthFailed, DeviceRevision: 2, CredentialRevision: 1}
	changed.LastAttempt = &Attempt{Code: TrustChanged, DeviceRevision: 2, CredentialRevision: 1}
	store := &scheduledRegistrationStore{
		apRegistrationJobStore: apRegistrationJobStore{state: State{
			Devices:     []Device{ap("fresh"), ap("timeout"), refused, changed, ap("busy"), ap("old")},
			Credentials: []SealedCredential{{Metadata: Credential{ID: "credential", Revision: 1}}},
			WrappedKey:  []byte{1},
		}},
		readings: map[string]*RadioReading{
			"fresh": {Perspective: "AP", Family: RadioRouterOSWirelessV6, Compatible: true, At: PPTime(now.Add(-3 * time.Minute))},
			"old":   {Perspective: "AP", Family: RadioRouterOSWirelessV6, Compatible: true, At: PPTime(now.Add(-11 * time.Minute))},
		},
	}
	remote := &scheduledRegistrationRemote{}
	s := NewWithInventory(radioLiveAuth{}, store, radioLiveVault{}, remote, radioLiveIDs{}, func() time.Time { return now })
	t.Cleanup(s.Close)
	s.Jobs["busy-job"] = &runningJob{Device: ap("busy"), Cancel: func() {}}
	var outcomes []Code
	schedule := make(apRegistrationSchedule)
	run := func() {
		s.refreshDueAPs(context.Background(), "profile", func() Code { return OK },
			func(_ string, _ time.Duration, code Code) { outcomes = append(outcomes, code) }, schedule)
	}
	run()
	if !reflect.DeepEqual(remote.calls, []string{"timeout", "old"}) || !reflect.DeepEqual(store.saved, []string{"old"}) {
		t.Fatalf("calls %v, publications %v", remote.calls, store.saved)
	}
	if len(s.Jobs) != 1 || equipment.APRegistrationAt(store.readings["old"]) != PPTime(now) {
		t.Fatal("schedule did not release its slot or refresh the stale reading")
	}
	if !reflect.DeepEqual(outcomes, []Code{equipment.APRegistrationTimeout, OK}) {
		t.Fatalf("a failed AP should not stop the next one, got %v", outcomes)
	}
	now = now.Add(7*time.Minute + apRegistrationCheckInterval)
	run()
	if !reflect.DeepEqual(remote.calls, []string{"timeout", "old", "fresh"}) {
		t.Fatalf("only the AP whose sample has just expired should run, got %v", remote.calls)
	}
}

func TestScheduledRegistrationRechecksStationModeAndResumesAPClients(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ap := Device{ID: "radio", Address: "192.0.2.17", Port: 22, Active: true, Role: RoleAP,
		Fingerprint: "pin", CredentialID: "credential", Revision: 2}
	store := &scheduledRegistrationStore{
		apRegistrationJobStore: apRegistrationJobStore{state: State{
			Devices:     []Device{ap},
			Credentials: []SealedCredential{{Metadata: Credential{ID: "credential", Revision: 1}}},
			WrappedKey:  []byte{1},
		}},
		readings: map[string]*RadioReading{},
	}
	remote := &scheduledRegistrationRemote{station: true}
	s := NewWithInventory(radioLiveAuth{}, store, radioLiveVault{}, remote, radioLiveIDs{}, func() time.Time { return now })
	t.Cleanup(s.Close)
	var outcomes []Code
	schedule := make(apRegistrationSchedule)
	run := func() {
		s.refreshDueAPs(t.Context(), "profile", func() Code { return OK },
			func(_ string, _ time.Duration, code Code) { outcomes = append(outcomes, code) }, schedule)
	}
	run()
	if mode := s.apRegistrationMode("profile", ap, 1); mode != equipment.APRegistrationStationMode || len(store.saved) != 0 {
		t.Fatalf("station mode should be informative without a saved failed reading: %s %v", mode, store.saved)
	}
	now = now.Add(EnlaceMACMaxAge - time.Second)
	run()
	if len(remote.calls) != 1 {
		t.Fatalf("station read was repeated before ten minutes: %v", remote.calls)
	}
	now = now.Add(time.Second)
	remote.station = false
	run()
	if !reflect.DeepEqual(outcomes, []Code{equipment.APRegistrationStationMode, OK}) {
		t.Fatalf("expected station and then a successful AP reading: %v", outcomes)
	}
	if mode := s.apRegistrationMode("profile", ap, 1); mode != OK || len(store.saved) != 1 {
		t.Fatalf("AP clients did not resume on the next round: %s %v", mode, store.saved)
	}
	if store.state.Devices[0].Role != RoleAP {
		t.Fatal("registration changed the device role")
	}
}
