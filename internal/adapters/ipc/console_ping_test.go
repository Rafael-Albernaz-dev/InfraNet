package ipc

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestCollectorPingConsoleDeliversAcceptanceAndOutput(t *testing.T) {
	peer, child := net.Pipe()
	t.Cleanup(func() { peer.Close() })
	defer child.Close()
	go func() {
		defer peer.Close()
		if _, err := readFrame(peer); err != nil {
			return
		}
		if writeFrame(peer, ConsoleEvent{Kind: "accepted"}) != nil {
			return
		}
		// ignored: the assertion below detects a missing output frame.
		_ = writeFrame(peer, ConsoleEvent{Kind: "output", Data: []byte("reply")})
	}()
	ctx, cancel := context.WithTimeout(t.Context(), Budget)
	defer cancel()
	transport := collectorStream{reader: child, writer: child, cancel: func() { child.Close() }, wait: func() error { return nil }}
	console, code := openRelayConsole(ctx, consoleHello{Ping: &PingStart{}}, transport)
	if code != foundation.OK {
		t.Fatalf("ping console lost the accepted frame on the relay: %s", code)
	}
	t.Cleanup(console.Close)
	if err := console.conn.SetReadDeadline(time.Now().Add(Budget)); err != nil {
		t.Fatal(err)
	}
	event, err := console.Next()
	if err != nil || event.Kind != "output" || string(event.Data) != "reply" {
		t.Fatalf("ping console lost the streamed reply: %+v %v", event, err)
	}
}

func TestConsoleLocalPingStreamsReplyAndSummaryOnStop(t *testing.T) {
	f := newInspectFixture(t)
	if err := AttachConsole(f.server, f.server.ensureInspect().hooks, nil); err != nil {
		t.Fatal(err)
	}
	ui := f.uiClient
	stream, code := ui.OpenPing(context.Background(), ui.profile, ui.activation, PingStart{Device: f.concID})
	if code != foundation.OK || stream == nil {
		t.Fatalf("could not open local ping: %s", code)
	}
	t.Cleanup(stream.Close)
	if err := stream.conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reply, err := stream.Next()
	if err != nil || reply.Kind != "output" || !strings.Contains(string(reply.Data), "127.0.0.1") {
		t.Fatalf("local ping did not stream a reply: %+v %v", reply, err)
	}
	if err := stream.Send(ConsoleInput{Kind: "stop"}); err != nil {
		t.Fatal(err)
	}
	var summary bool
	for {
		event, err := stream.Next()
		if err != nil {
			t.Fatal(err)
		}
		if event.Kind == "ended" {
			if !summary || event.Code != foundation.Code(equipment.Cancelled) {
				t.Fatalf("ping ended with code=%s, summary received=%t", event.Code, summary)
			}
			break
		}
		summary = summary || strings.Contains(string(event.Data), "packets transmitted")
	}
}
