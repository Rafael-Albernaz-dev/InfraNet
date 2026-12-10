package radio

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

type apRegistrationJobStore struct {
	Store
	state State
}

func (s apRegistrationJobStore) ReadEquipment(context.Context, string) (State, Code) {
	return s.state, OK
}

type apRegistrationJobRemote struct{ Remote }

func (apRegistrationJobRemote) ReadRadioRegistration(_ context.Context, _ Device, _, _ string, check func() Code) (*RadioReading, Code) {
	if code := check(); code != OK {
		return nil, code
	}
	return &RadioReading{Perspective: "AP", Family: RadioRouterOSWirelessV6, Compatible: true}, OK
}

func TestAPRegistrationRoundsDoNotFillJobHistory(t *testing.T) {
	ap := Device{ID: radioLiveUUID(), Active: true, Role: RoleAP, Fingerprint: "test", CredentialID: radioLiveUUID()}
	store := apRegistrationJobStore{state: State{
		Devices:     []Device{ap},
		Credentials: []SealedCredential{{Metadata: Credential{ID: ap.CredentialID, Revision: 1}}},
		WrappedKey:  []byte{1},
	}}
	now := time.Now()
	s := NewWithInventory(radioLiveAuth{}, store, radioLiveVault{}, apRegistrationJobRemote{}, radioLiveIDs{}, func() time.Time { return now })
	t.Cleanup(s.Close)
	q := Command{Op: "radio.start", Authority: 1, Scope: access.Command{
		Profile: "test", ExpectedProfile: "test", Activation: "active", ExpectedActivation: "active",
	}}
	other := radioLiveUUID()
	s.Jobs[other] = &runningJob{Device: ap, RadioInput: RadioInput{Mode: RadioOnce}, Released: true, Finished: now, Cancel: func() {}}
	for i := range MaxJobs + 8 {
		in := RadioInput{DeviceID: ap.ID, Operation: radioLiveUUID(), Mode: equipment.RadioModeRegistration}
		job, code := s.startAPRegistration(context.Background(), q, in)
		if code != OK {
			t.Fatalf("registration round %d: %s", i+1, code)
		}
		s.WG.Wait()
		stored := s.Jobs[job.ID]
		if stored == nil {
			t.Fatalf("round %d disappeared", i+1)
		}
		if stored.View.State != "SUCCEEDED" || stored.Radio == nil {
			t.Fatalf("round %d did not retain a successful result: %+v", i+1, stored.View)
		}
		replay, code := s.startAPRegistration(context.Background(), q, in)
		if code != OK || replay == nil || replay.ID != job.ID {
			t.Fatalf("round %d replay did not return its completed job", i+1)
		}
	}
	if s.Jobs[other] == nil || len(s.Jobs) != 2 {
		t.Fatalf("expected the manual read and latest registration, got %d jobs", len(s.Jobs))
	}
}

type stationRegistrationSource struct{}

func (stationRegistrationSource) Snapshot(string, time.Time) (map[string]pulse.DeviceReading, bool) {
	return nil, false
}

func (stationRegistrationSource) OpenAPRegistration(context.Context, string, string) (*RadioReading, Code) {
	return nil, equipment.APRegistrationStationMode
}

func TestOpenRegistrationJobCompletesSuccessfullyInStationMode(t *testing.T) {
	ap := Device{ID: radioLiveUUID(), Active: true, Role: RoleAP, Fingerprint: "test", CredentialID: radioLiveUUID()}
	store := apRegistrationJobStore{state: State{
		Devices:     []Device{ap},
		Credentials: []SealedCredential{{Metadata: Credential{ID: ap.CredentialID, Revision: 1}}},
	}}
	s := NewWithInventory(radioLiveAuth{}, store, radioLiveVault{}, apRegistrationJobRemote{}, radioLiveIDs{}, time.Now)
	t.Cleanup(s.Close)
	s.Live = stationRegistrationSource{}
	q := Command{Op: "radio.start", Authority: 1, Scope: access.Command{
		Profile: "test", ExpectedProfile: "test", Activation: "active", ExpectedActivation: "active",
	}}
	job, code := s.startAPRegistration(context.Background(), q,
		RadioInput{DeviceID: ap.ID, Operation: radioLiveUUID(), Mode: equipment.RadioModeRegistration})
	if code != OK {
		t.Fatal(code)
	}
	s.WG.Wait()
	finished := s.Jobs[job.ID]
	if finished.View.State != "SUCCEEDED" || finished.View.Code != OK ||
		finished.Radio == nil || finished.Radio.APCode != equipment.APRegistrationStationMode {
		t.Fatalf("station mode should be a successful job with a mode receipt: %+v", finished)
	}
}
