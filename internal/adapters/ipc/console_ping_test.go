package ipc

import (
	"context"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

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
