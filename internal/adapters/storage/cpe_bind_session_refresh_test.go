package storage

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
)

type bindingSnapshotRemote struct {
	equipment.Remote
	before, after func()
	registration  func() (*equipment.RadioReading, equipment.Code)
	readFailure   equipment.Code
}

func (r bindingSnapshotRemote) ReadRadio(_ context.Context, _ equipment.Device, _, _ string, _ equipment.RadioFamily,
	check func() equipment.Code,
) (*equipment.RadioReading, equipment.Code) {
	r.before()
	if code := check(); code != equipment.OK {
		return nil, code
	}
	if r.readFailure != "" {
		return nil, r.readFailure
	}
	r.after()
	return &equipment.RadioReading{WirelessMAC: "02:00:00:00:00:00"}, equipment.OK
}

func (r bindingSnapshotRemote) ReadRadioRegistration(_ context.Context, _ equipment.Device, _, _ string,
	check func() equipment.Code,
) (*equipment.RadioReading, equipment.Code) {
	if code := check(); code != equipment.OK {
		return nil, code
	}
	return r.registration()
}

func TestCPEBindRefreshesExpiredAPRegistrationBeforeReadingCPE(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	row, in := prepareRefreshedBind(t, f)
	f.service.Now = func() time.Time { return time.Now().Add(6 * time.Minute) }
	reads := 0
	f.service.Remote = bindingSnapshotRemote{Remote: f.remote, before: func() {}, after: func() {},
		registration: func() (*equipment.RadioReading, equipment.Code) {
			reads++
			return &equipment.RadioReading{
				Family: equipment.RadioRouterOSWirelessV6, Perspective: "AP",
				Clients: []equipment.RadioClient{{MAC: row.Caller, Interface: "wlan1", BSSID: "02:00:00:FF:00:01"}},
			}, equipment.OK
		}}
	assertRefreshedBind(t, f, in, row.Login, equipment.OK)
	f.service.WG.Wait()
	if reads != 1 {
		t.Fatalf("expected exactly one AP Registration refresh, got %d", reads)
	}
}

func TestCPEBindFollowsSessionIdentityThroughRefreshedObservations(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		change  func(*equipment.PPRow)
		missing bool
		want    equipment.Code
	}{
		{name: "same identity in three fresh observations", want: equipment.OK},
		{name: "caller changed while reading", change: func(r *equipment.PPRow) { r.Caller = "02:00:00:00:00:22" },
			want: equipment.CodePingSessionChanged},
		{name: "offline before saving", missing: true,
			want: equipment.CodePingSessionChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newEnlaceFixture(t, 1)
			before, in := prepareRefreshedBind(t, f)
			publish := func(change func(*equipment.PPRow)) {
				row := before
				row.ID = uuid.NewString()
				if change != nil {
					change(&row)
				}
				f.publish(t, []equipment.PPRow{row})
			}
			publish(nil)
			r := bindingSnapshotRemote{Remote: f.remote, before: func() { publish(tc.change) }, after: func() {
				if tc.missing {
					f.publish(t, nil)
					return
				}
				publish(nil)
			}}
			f.service.Remote = r
			assertRefreshedBind(t, f, in, before.Login, tc.want)
		})
	}
}

func TestCPEBindReportsTimeoutAtCPEReadAndLeavesNoLink(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	row, in := prepareRefreshedBind(t, f)
	f.service.Remote = bindingSnapshotRemote{Remote: f.remote, before: func() {},
		readFailure: equipment.RadioCodeDeadlineExceeded}
	job := assertRefreshedBind(t, f, in, row.Login, equipment.RadioCodeDeadlineExceeded)
	if job.State != "FAILED" || job.CPEBindStage != equipment.CPEBindRead {
		t.Fatalf("expected SSH read failure, got %s at %s", job.State, job.CPEBindStage)
	}
}

func prepareRefreshedBind(t *testing.T, f *enlaceFixture) (equipment.PPRow, equipment.RadioInput) {
	t.Helper()
	effect := savedCPEBindFixture(t, f)
	d := effect.Device
	d.Fingerprint = "SHA256:synthetic-cpe"
	code := f.j.st.UpdateEquipment(context.Background(), companyX, func(st *equipment.State) equipment.Code {
		st.Devices = append(st.Devices, d)
		return equipment.OK
	})
	if code != equipment.OK {
		t.Fatal(code)
	}
	row := f.observation.Rows[0]
	identity := equipment.IdentityOfSession(row)
	in := equipment.RadioInput{
		DeviceID: f.target.Device.ID, Mode: equipment.RadioOnce, Operation: effect.Operation,
		ObservationID: f.observation.ID, RowID: row.ID, Session: &identity,
		Bind: &equipment.CPEBindInput{AP: effect.Link.AP, MAC: effect.Link.MAC, Address: d.Address, Credential: d.CredentialID},
	}
	return row, in
}

func assertRefreshedBind(t *testing.T, f *enlaceFixture, in equipment.RadioInput, login string, want equipment.Code) *equipment.Job {
	t.Helper()
	ctx := context.Background()
	q := equipmentScope(f.j)
	q.Op = "radio.start"
	view, code := f.service.HandleRadio(ctx, q, in)
	if code != equipment.OK || view.Job == nil {
		t.Fatalf("bind did not start: %s", code)
	}
	jobID := view.Job.ID
	q.Op = "radio.status"
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		view, code = f.service.HandleRadio(ctx, q, equipment.RadioInput{JobID: jobID})
		if code != equipment.OK || view.Job == nil {
			t.Fatalf("bind status: %s", code)
		}
		if view.Job.State == "RUNNING" {
			continue
		}
		if view.Job.Code != want {
			t.Fatalf("bind result: %s, want %s", view.Job.Code, want)
		}
		if want == equipment.OK && view.Job.CPEBindStage != equipment.CPEBindSave {
			t.Fatalf("expected the save stage on success, got %s", view.Job.CPEBindStage)
		}
		links, code := f.j.st.RadioLinks(ctx, companyX, f.target.Device.ID, login)
		if code != equipment.OK || (len(links) == 1) != (want == equipment.OK) {
			t.Fatalf("wrong link count of %d: %s", len(links), code)
		}
		return view.Job
	}
	t.Fatal("manual bind did not finish")
	return nil
}
