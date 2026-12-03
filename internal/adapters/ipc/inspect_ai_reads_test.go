package ipc

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"

	"infradesktop/internal/modules/foundation"
)

func TestAIDiagnosticScopeUsesOneRelayAcrossReadLanes(t *testing.T) {
	var connections atomic.Int32
	relay := newCollectorClient(CollectorEndpoint{}, func(context.Context) (*relayProcess, error) {
		connections.Add(1)
		local, peer := net.Pipe()
		go echoDiagnosticFixture(peer)
		return newRelayProcess(func() { local.Close() }, local, local, func() error { return nil }), nil
	})
	client := &InspectClient{transport: &Client{relay: relay}}
	client.PinAIDiagnosticCompany("company-synthetic")
	t.Cleanup(client.Close)
	for i, op := range []string{"inspect.resume", "inventory.list", "inspect.events",
		"pppoe.ppp-list", "inspect.status", "log.list", "radio.status", "pppoe.monitor-current"} {
		response, err := client.transport.relay.exchange(t.Context(), Request{Op: op, RequestID: fmt.Sprint(i), Version: 1})
		if err != nil || response.Code != foundation.OK {
			t.Fatalf("%s: %s %v", op, response.Code, err)
		}
	}
	if actual := connections.Load(); actual != 1 {
		t.Fatalf("preparation and five reads opened %d connections", actual)
	}
	t.Log("preparation and five reads: 1 relay")
}

func echoDiagnosticFixture(peer net.Conn) {
	defer peer.Close()
	for {
		frame, err := readFrame(peer)
		if err != nil {
			return
		}
		var req Request
		if strict(frame, &req) != nil {
			return
		}
		res := Response{Version: 1, RequestID: req.RequestID, Code: foundation.OK}
		if writeFrame(peer, res) != nil {
			return
		}
	}
}
