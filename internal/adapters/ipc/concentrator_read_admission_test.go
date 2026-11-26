package ipc

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/testwait"
)

func TestConcentratorReadAllowsRefreshAndCollectionOnSameEndpoint(t *testing.T) {
	inSSH, release := make(chan struct{}, 1), make(chan struct{})
	j := newConcReleaseJourney(t, func() {
		inSSH <- struct{}{}
		<-release
	})
	defer close(release)
	_, read := startConcReleaseJob(j, equipment.ConcDNS)
	select {
	case <-inSSH:
	case <-time.After(time.Until(testwait.Limit(t))):
		t.Fatal("the visible reading did not reach the router")
	}
	call := func(q Request, expected foundation.Code) Response {
		t.Helper()
		r := j.client.Call(context.Background(), q)
		if r.Code != expected {
			t.Fatalf("%s = %s, want %s", q.Op, r.Code, expected)
		}
		return r
	}
	request := func(op string, in *EquipmentInput) Request {
		return Request{Op: op, ExpectedProfile: j.client.profile, ExpectedActivation: j.client.activation, Equipment: in}
	}
	refresh := call(request("device.query-start", &EquipmentInput{
		ID: j.device, Revision: 2, Operation: uuid.NewString(),
	}), foundation.OK).Data.Equipment.Job
	if completed := pollEquipmentFixture(t, call, request, refresh.ID); completed.State != "SUCCEEDED" {
		t.Fatalf("sheet refresh did not complete: %s", completed.Code)
	}
	j.call("pppoe.collect-start", equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString()}, foundation.OK)
	state := j.call("pppoe.read-status", equipment.PPInput{JobID: read}, foundation.OK).Data.PPPoE.Job
	if state.State != "RUNNING" {
		t.Fatalf("foreground operations must coexist with the active reading, got %s", state.State)
	}
}
