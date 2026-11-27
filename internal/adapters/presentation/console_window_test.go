package presentation

import "testing"

type recordedConsoleStream struct {
	terminalStream
	closed bool
}

func (s *recordedConsoleStream) close() { s.closed = true }

func TestNativeConsoleCloseReleasesStreamAndWindowSlot(t *testing.T) {
	window := ConsoleWindowTarget{Device: "6df3ec98-2d95-4073-8b81-cba1f1eb0404"}
	var streams terminalStreams
	for _, ticket := range []string{"first", "second", "third", "fourth"} {
		if !streams.reserveWindow(ticket, consoleWindowScope{}, window) {
			t.Fatal("available slot was rejected")
		}
	}
	if streams.reserveWindow("fifth", consoleWindowScope{}, window) {
		t.Fatal("fifth terminal window was admitted")
	}
	lease := streams.windows["first"]
	lease.owner = 9
	streams.windows["first"] = lease
	stream := &recordedConsoleStream{}
	id := streams.add(9, stream)
	streams.releaseWindow("first")
	if !stream.closed || streams.get(id) != nil || !streams.reserveWindow("fifth", consoleWindowScope{}, window) {
		t.Fatal("native close did not free both stream and slot")
	}
	late := &recordedConsoleStream{}
	if streams.add(9, late) != "" || !late.closed {
		t.Fatal("late stream survived the native close")
	}
}
