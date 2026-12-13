package routerssh

import (
	"context"
	"net"
	"testing"

	"infradesktop/internal/modules/equipment"
)

func TestInspectorReportsConnectionFailureBeforeAnyCommand(t *testing.T) {
	local, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := local.Addr().(*net.TCPAddr).Port
	if err := local.Close(); err != nil {
		t.Fatal(err)
	}
	registry := NewRegistry()
	defer registry.Close()
	target := equipment.PPTarget{Device: equipment.Device{ID: "fixture-radio", Address: "127.0.0.1", Port: port}}
	check := func() equipment.Code { return equipment.OK }
	for _, result := range []ProbeResult{
		registry.InspectProbe(context.Background(), target, "fixture", "wom", check),
		registry.RunAgentRead(context.Background(), target, "fixture", "uptime", check),
	} {
		if result.Code != equipment.RadioCodeConnectFailed || result.Reason != InspectReasonConnect ||
			result.Bytes != 0 || result.CommandMS != 0 {
			t.Fatalf("expected a connection failure with no command time or bytes, got %+v", result)
		}
	}
}
