package ipc

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
)

func TestPPPoELiveFiniteWindow(t *testing.T) {
	t.Parallel()
	j := newPPJourney(t, sshfixture.Config{PPRows: 1, RealTime: true})
	o := j.collect(uuid.NewString())
	row := j.call("pppoe.sessions-list", equipment.PPInput{DeviceID: j.device, ObservationID: o.ID}, foundation.OK).Data.PPPoE.Rows[0]
	in := equipment.PPInput{
		DeviceID: j.device, Revision: 2, Operation: uuid.NewString(),
		Scope: string(equipment.RadioLive), ObservationID: o.ID, RowIDs: []string{row.ID},
	}
	before, c := j.store.ReadEquipment(context.Background(), j.client.profile)
	if c != equipment.OK {
		t.Fatal(c)
	}
	started := time.Now()
	job := j.call("pppoe.read-start", in, foundation.OK).Data.PPPoE.Job
	j.call("pppoe.collect-start", equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString()}, foundation.Busy)
	var final *equipment.PPView
	seen := map[string]bool{}
	deadline := time.Now().Add(63 * time.Second)
	for time.Now().Before(deadline) {
		final = j.call("pppoe.read-status", equipment.PPInput{JobID: job.ID}, foundation.OK).Data.PPPoE
		if final.Read != nil {
			if len(final.Read.Rows) != 1 {
				t.Fatal("live accumulated historical rows")
			}
			seen[final.Read.Ended] = true
		}
		if final.Job.State != "RUNNING" {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if final == nil || final.Job.State != "SUCCEEDED" || final.Read == nil || len(seen) < 2 {
		t.Fatal("live failed finite repeated reading", final.Job)
	}
	if final.Read.Duration > int64(60*time.Second) {
		t.Fatal("live exceeded60s", final.Read.Duration)
	}
	after, c := j.store.ReadEquipment(context.Background(), j.client.profile)
	if c != equipment.OK || len(after.Operations) != len(before.Operations) {
		t.Fatal("live sample wrote permanent receipt")
	}
	t.Logf(
		"synthetic live elapsed=%s observed_batches=%d ssh_commands=%d last_result_bytes_bounded=%v",
		time.Since(started), len(seen), j.peer.Commands.Load(), equipment.PPReadWithinBudget(final.Read),
	)
}
