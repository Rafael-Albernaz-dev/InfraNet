package ipc

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/pulse"
)

func TestInspectorNetworkTimelineOrdersRecordedTransitions(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	start := time.Now().Add(-10 * time.Minute)
	resumed, offline := start.Add(time.Minute), start.Add(2*time.Minute)
	for _, sample := range []struct {
		snapshot pulse.Snapshot
		at       time.Time
	}{
		{pulse.Snapshot{Network: pulse.EdgeUnreachable, Reason: pulse.ReasonVPNDown, NetworkSince: start}, start},
		{pulse.Snapshot{Network: pulse.NetworkOK}, resumed},
		{pulse.Snapshot{Network: pulse.NetworkOK, Devices: map[string]pulse.DeviceStatus{
			fx.apID: {State: pulse.Offline, Address: "192.0.2.6", Since: offline},
		}}, offline},
	} {
		if err := fx.store.SavePresence(ctx, fx.companyID, sample.snapshot, sample.at); err != nil {
			t.Fatal(err)
		}
	}
	events, code := fx.inspector.NetworkEvents(ctx, fx.apID, time.Hour, "")
	if code != foundation.OK || len(events) < 3 {
		t.Fatalf("timeline unavailable: %s, number of events=%d", code, len(events))
	}
	want := []string{string(pulse.Offline), "VPN_UP", "VPN_DOWN"}
	for i, kind := range want {
		if events[i].Kind != kind {
			t.Errorf("event %d = %s; expected %s", i, events[i].Kind, kind)
		}
	}
}
