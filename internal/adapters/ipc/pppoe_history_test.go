package ipc

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

func TestSessionHistoryIPCAllDropsAndCursorInvalidOnGenerationChange(t *testing.T) {
	t.Parallel()
	var count, tick atomic.Int32
	count.Store(20)
	j := newPPJourney(t, sshfixture.Config{
		PPPoE: func() string {
			return sshfixture.PPPoETranscript(int(count.Load()), "7.26", int(tick.Add(1)))
		},
	})
	// First collection opens 20 sessions; second collection with 0 rows closes all 20 as drops.
	j.collect(uuid.NewString())
	count.Store(0)
	j.collect(uuid.NewString())

	// Query all concentrators & all logins via IPC with history_period="7d".
	p1 := j.call("pppoe.session-history", equipment.PPInput{HistoryPeriod: "7d"}, foundation.OK).Data.PPPoE
	if p1.Total != 20 || len(p1.History) != equipment.PageSize || p1.Next == "" {
		t.Fatalf("page 1: total=%d len=%d next=%q", p1.Total, len(p1.History), p1.Next)
	}
	// Page 2 succeeds while generation is unchanged.
	p2 := j.call("pppoe.session-history", equipment.PPInput{
		HistoryPeriod: "7d",
		Cursor:        p1.Next,
	}, foundation.OK).Data.PPPoE
	if len(p2.History) != 4 || p2.Next != "" {
		t.Fatalf("page 2: len=%d next=%q", len(p2.History), p2.Next)
	}

	// New collection mutates history generation -> stale cursor must fail with CURSOR_INVALID.
	count.Store(1)
	j.collect(uuid.NewString())
	r := j.client.Call(context.Background(), Request{
		Op:                 "pppoe.session-history",
		ExpectedProfile:    j.client.profile,
		ExpectedActivation: j.client.activation,
		PPPoE: &equipment.PPInput{
			HistoryPeriod: "7d",
			Cursor:        p1.Next,
		},
	})
	if r.Code != foundation.Code(equipment.CursorInvalid) {
		t.Fatalf("stale generation cursor: got %s, want CURSOR_INVALID", r.Code)
	}
}
