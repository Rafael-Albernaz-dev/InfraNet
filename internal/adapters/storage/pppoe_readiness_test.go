package storage

import (
	"bytes"
	"context"
	"errors"
	"github.com/google/uuid"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
	"sync/atomic"
	"testing"
	"time"
)

func awaitPPReadinessJob(t *testing.T, s *equipment.Service, status equipment.Command, jobID string) *equipment.Job {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v, c := s.HandlePP(context.Background(), status, equipment.PPInput{JobID: jobID})
		if c != equipment.OK {
			t.Fatal(c)
		}
		if v.Job.State != "RUNNING" {
			return v.Job
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("job did not terminate")
	return nil
}

func runPPPoEProviderReadinessCase(t *testing.T, mode int32) {
	t.Helper()
	j := newJourneyWithCompany(t)
	var providerState atomic.Int32
	provider := vault.New(func() ([]byte, error) {
		switch providerState.Load() {
		case 1:
			return nil, errors.New("synthetic unavailable")
		case 2:
			return bytes.Repeat([]byte{38}, 32), nil
		default:
			return bytes.Repeat([]byte{37}, 32), nil
		}
	})
	peer, e := sshfixture.Start(sshfixture.Config{})
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	remote := ppHeldReturn{returned: make(chan struct{}), release: make(chan struct{})}
	s := equipment.New(j.svc, j.st, provider, remote, equipmentIDs{}, time.Now)
	released := false
	defer func() {
		if !released {
			close(remote.release)
		}
		s.Close()
	}()
	_, d := setupEquipment(t, j, s, peer.Port())
	if c := j.st.UpdateEquipment(context.Background(), companyX, func(st *equipment.State) equipment.Code {
		st.Devices[0].Fingerprint, st.Devices[0].Revision = peer.Fingerprint(), 2
		return equipment.OK
	}); c != equipment.OK {
		t.Fatal(c)
	}
	q := equipmentScope(j)
	q.Op = "pppoe.collect-start"
	v, c := s.HandlePP(context.Background(), q, equipment.PPInput{DeviceID: d.ID, Revision: 2, Operation: uuid.NewString()})
	if c != equipment.OK {
		t.Fatal(c)
	}
	select {
	case <-remote.returned:
	case <-time.After(3 * time.Second):
		t.Fatal("adapter return barrier")
	}
	providerState.Store(mode)
	close(remote.release)
	released = true
	status := q
	status.Op = "pppoe.collect-status"
	job := awaitPPReadinessJob(t, s, status, v.Job.ID)
	assertPPProviderReadinessOutcome(t, j, d.ID, mode, job, peer.Auth.Load())
}

func assertPPProviderReadinessOutcome(t *testing.T, j *journey, deviceID string, mode int32, job *equipment.Job, auths int32) {
	t.Helper()
	cur, c := j.st.PPCurrent(context.Background(), companyX, deviceID)
	if c != equipment.OK {
		t.Fatal(c)
	}
	if mode == 0 {
		if job.Code != equipment.OK || cur.Current == nil {
			t.Fatal("legitimate ready provider blocked", job)
		}
	} else if job.Code != equipment.VaultUnavailable || job.State != "FAILED" ||
		cur.Current != nil || cur.Attempt == nil ||
		cur.Attempt.Code != equipment.VaultUnavailable || cur.Attempt.State != "FAILED" {
		t.Fatal("unready provider published", mode, job)
	}
	if auths != 1 {
		t.Fatal("repeated authentication")
	}
}

func TestPPPoEProviderReadinessDuringBlockedJob(t *testing.T) {
	t.Parallel()
	for _, mode := range []int32{0, 1, 2} {
		t.Run(map[int32]string{0: "stable-positive", 1: "missing", 2: "changed-key"}[mode], func(t *testing.T) {
			t.Parallel()
			runPPPoEProviderReadinessCase(t, mode)
		})
	}
}
