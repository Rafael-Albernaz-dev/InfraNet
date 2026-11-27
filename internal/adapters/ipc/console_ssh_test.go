package ipc

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/terminal"
	"infradesktop/internal/testsupport/sshfixture"
)

func TestConsoleStreamsPTYWhileManagedReadsRemainAvailable(t *testing.T) {
	resizes := make(chan [2]uint32, 16)
	terms := make(chan string, 16)
	fixture := sshfixture.Config{Family: "v6", Terminal: echoTerminal,
		Command: terminalFixtureResource,
		OnPTY: func(term string, cols, rows uint32) {
			if cols == 120 && rows == 32 {
				terms <- term
			}
		},
		OnResize: func(cols, rows uint32) { resizes <- [2]uint32{cols, rows} },
	}
	f := newInspectFixtureWithSSH(t, fixture)
	if err := AttachConsole(f.server, f.server.ensureInspect().hooks, f.store.RecordTerminal); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for range 4 {
		wire := openFixtureTerminal(t, f)
		assertTerminalReady(t, wire)
		select {
		case term := <-terms:
			if term != "xterm-256color" {
				t.Fatalf("terminal type = %s", term)
			}
		case <-time.After(Budget):
			t.Fatal("SSH peer did not receive a PTY request")
		}
		assertTerminalEchoAndResize(t, wire, resizes)
	}
	_, code := f.uiClient.OpenTerminal(ctx, f.uiClient.profile, f.uiClient.activation, TerminalStart{Device: f.concID})
	if code != foundation.Code(equipment.Limit) {
		t.Fatalf("fifth terminal returned %s", code)
	}
	if code = f.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	report, code := f.inspector.Exec(ctx, f.concID, "/system resource print")
	if code != foundation.OK || report.ProbeResult == nil || report.Code != equipment.OK || !strings.Contains(report.Text, "cpu-load: 13%") {
		t.Fatalf("managed read with terminal slots full: %#v %s", report.ProbeResult, code)
	}
}

func echoTerminal(ch io.ReadWriteCloser) {
	if _, err := io.WriteString(ch, "[reader@RouterOS] > "); err != nil {
		return
	}
	// ignored: the fixture's terminal intentionally ends when its caller closes.
	_, _ = io.Copy(ch, ch)
}

func openFixtureTerminal(t *testing.T, f *inspectFixture) *ConsoleClient {
	t.Helper()
	stream, code := f.uiClient.OpenTerminal(context.Background(), f.uiClient.profile, f.uiClient.activation,
		TerminalStart{Device: f.concID})
	if code != foundation.OK || stream == nil {
		t.Fatalf("could not open console: %s", code)
	}
	t.Cleanup(stream.Close)
	if err := stream.conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return stream
}

func assertTerminalReady(t *testing.T, c *ConsoleClient) {
	t.Helper()
	var output string
	ready := false
	for !ready || !strings.HasSuffix(output, "] > ") {
		event, err := c.Next()
		if err != nil || event.Kind == "ended" {
			t.Fatalf("console stopped: %s %v", event.Code, err)
		}
		ready = ready || event.Kind == "ready" && event.Info != nil && event.Info.Port != 0
		output += string(event.Data)
	}
}

func assertTerminalEchoAndResize(t *testing.T, c *ConsoleClient, resizes <-chan [2]uint32) {
	t.Helper()
	input := "/system resource print\r  /interface print where name=\"ether1\"\r"
	if err := c.Send(ConsoleInput{Kind: "input", Data: []byte(input)}); err != nil {
		t.Fatal(err)
	}
	var output string
	for len(output) < len(input) {
		event, err := c.Next()
		if err != nil || event.Kind == "ended" {
			t.Fatalf("console stopped: %s %v", event.Code, err)
		}
		output += string(event.Data)
	}
	if output != input {
		t.Fatalf("input changed: %q", output)
	}
	if err := c.Send(ConsoleInput{Kind: "resize", Columns: 100, Rows: 22}); err != nil {
		t.Fatal(err)
	}
	select {
	case size := <-resizes:
		if size != [2]uint32{100, 22} {
			t.Fatalf("unexpected PTY dimensions: %v", size)
		}
	case <-time.After(Budget):
		t.Fatal("no resize at SSH peer")
	}
}

func terminalFixtureResource(command string) (string, bool) {
	if command == "/system resource print" {
		return "cpu-load: 13%\n", true
	}
	return "", false
}

func TestConsoleScopeEndReleasesSSHAndRecordsReceipt(t *testing.T) {
	f := newInspectFixtureWithSSH(t, sshfixture.Config{Family: "v6", Terminal: echoTerminal})
	if err := AttachConsole(f.server, f.server.ensureInspect().hooks, f.store.RecordTerminal); err != nil {
		t.Fatal(err)
	}
	s := openFixtureTerminal(t, f)
	assertTerminalReady(t, s)
	if err := s.Send(ConsoleInput{Kind: "input", Data: []byte("synthetic-content\x7f\r")}); err != nil {
		t.Fatal(err)
	}
	assertAuditGapRecorded(t, f)
	if err := s.Send(ConsoleInput{Kind: "scope-end"}); err != nil {
		t.Fatal(err)
	}
	event, err := s.Next()
	for err == nil && event.Kind == "output" {
		event, err = s.Next()
	}
	if err != nil || event.Kind != "ended" || event.Code != foundation.ProfileChanged {
		t.Fatalf("scope end returned %+v %v", event, err)
	}
	// Wait for EOF because the closure receipt and release precede socket disposal.
	// ignored: the final read must end at the transport boundary.
	if _, err := s.Next(); err != io.EOF {
		t.Fatalf("scope end left the socket open: %v", err)
	}
	// ignored: the exact returned rows determine whether both receipts exist.
	rows, _, code := f.store.ListDeviceLog(context.Background(), f.companyID, equipment.LogQuery{DeviceID: f.concID, Category: "terminal"})
	if code != equipment.OK || len(rows) != 3 || !strings.Contains(rows[0].Message, "troca de empresa") {
		t.Fatalf("terminal lifecycle receipts missing: rows=%d code=%s", len(rows), code)
	}
}

func assertAuditGapRecorded(t *testing.T, f *inspectFixture) {
	t.Helper()
	deadline := time.Now().Add(Budget)
	for time.Now().Before(deadline) {
		// ignored: the rows provide sufficient evidence of the recorded receipt.
		rows, _, code := f.store.ListDeviceLog(context.Background(), f.companyID,
			equipment.LogQuery{DeviceID: f.concID, Category: "terminal"})
		if code == equipment.OK && len(rows) == 2 {
			if rows[0].Message != "Linha não reconhecida pelo eco" {
				t.Fatal("ambiguous submission was not recorded without content")
			}
			events, _, eventCode := f.store.ListEvents(context.Background(), f.companyID,
				equipment.EventQuery{DeviceID: f.concID, Kind: terminal.Event})
			for _, event := range events {
				if eventCode == equipment.OK && event.Subject == string(terminal.Unrecognized) &&
					event.After == rows[0].Message && event.Started == rows[0].At {
					return
				}
			}
			t.Fatal("audit receipt did not appear with the same timestamp in Events")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ambiguous submission was absent from the terminal log")
}
