package ipc

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
	"infradesktop/internal/testsupport/testwait"
)

func TestConcentratorReadReleasesCompletedJobsOnly(t *testing.T) {
	t.Run("forty finite reads reclaim their slots", func(t *testing.T) {
		j := newConcReleaseJourney(t, nil)
		for range 40 {
			in, id := startConcReleaseJob(j, equipment.ConcDNS)
			result := awaitReleasedConcJob(t, j, id)
			if result.Job.State != "SUCCEEDED" || result.Read == nil {
				t.Fatalf("finite read did not complete: %s", result.Job.Code)
			}
			j.call("pppoe.read-cancel", in, foundation.OK)
		}
	})
	t.Run("running read is cancelled and remains addressable", func(t *testing.T) {
		seen, proceed := make(chan struct{}, 1), make(chan struct{})
		j := newConcReleaseJourney(t, func() {
			seen <- struct{}{}
			<-proceed
		})
		defer close(proceed)
		in, id := startConcReleaseJob(j, equipment.ConcDNS)
		select {
		case <-seen:
		case <-time.After(time.Until(testwait.Limit(t))):
			t.Fatal("read did not reach SSH")
		}
		j.call("pppoe.read-cancel", in, foundation.OK)
		view := j.call("pppoe.read-status", equipment.PPInput{JobID: id}, foundation.OK).Data.PPPoE
		if view.Job.State != "CANCELLED" {
			t.Fatalf("running job state after cancel: %s", view.Job.State)
		}
	})
	t.Run("completed health is retained", func(t *testing.T) {
		j := newConcReleaseJourney(t, nil)
		in, id := startConcReleaseJob(j, "health")
		awaitReleasedConcJob(t, j, id)
		j.call("pppoe.read-cancel", in, foundation.OK)
		view := j.call("pppoe.read-status", equipment.PPInput{JobID: id}, foundation.OK).Data.PPPoE
		if view.Job == nil || view.Job.ID != id {
			t.Fatal("health job was purged outside the B1 scope")
		}
	})
}

func newConcReleaseJourney(t *testing.T, beforeDNS func()) *ppJourney {
	t.Helper()
	dns := deviceparse.ConcInventoryCommands()["dns"]
	j := newPPJourney(t, sshfixture.Config{Family: "v6", Command: func(command string) (string, bool) {
		if command != dns {
			return "", false
		}
		if beforeDNS != nil {
			beforeDNS()
		}
		return "servers: 192.0.2.53\nallow-remote-requests: no\n", true
	}})
	setConcentratorTestRole(t, j)
	return j
}

func startConcReleaseJob(j *ppJourney, scope string) (equipment.PPInput, string) {
	in := equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString(), Scope: scope}
	job := j.call("pppoe.read-start", in, foundation.OK).Data.PPPoE.Job
	return equipment.PPInput{DeviceID: in.DeviceID, Operation: in.Operation}, job.ID
}

func awaitReleasedConcJob(t *testing.T, j *ppJourney, id string) *equipment.PPView {
	t.Helper()
	for deadline := testwait.Limit(t); time.Now().Before(deadline); {
		view := j.call("pppoe.read-status", equipment.PPInput{JobID: id}, foundation.OK).Data.PPPoE
		if view.Job.State != "RUNNING" && fixtureJobReleased(j.svc, id) {
			return view
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("read job did not reach Released")
	return nil
}
