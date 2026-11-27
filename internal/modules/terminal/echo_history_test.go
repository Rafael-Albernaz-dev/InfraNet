package terminal

import (
	"testing"
)

func TestHistoryRequiresEchoAfterPromptBeforeRecording(t *testing.T) {
	h := EchoHistory{Dialect: Shell}
	h.Observe([]byte("shell# "))
	h.Input([]byte("passwd\r"))
	if got := h.Observe([]byte("passwd\r\nNew password: ")); len(got) != 1 || got[0].Line != "passwd" {
		t.Fatalf("missing echoed command: %v", got)
	}
	h.Input([]byte("secret-without-echo\r"))
	if got := h.Observe([]byte("\r\nRetype password: ")); len(got) != 0 {
		t.Fatal("password prompt entered the history")
	}
	h.Observe([]byte("\r\nshell# "))
	h.Input([]byte("uptime\r"))
	if got := h.Observe([]byte("uptime\r\nclock result\r\nshell# ")); len(got) != 1 || got[0].Line != "uptime" {
		t.Fatalf("history contains terminal output: %v", got)
	}
}

func TestAmbiguousTerminalSubmissionsNeverRetainText(t *testing.T) {
	h := EchoHistory{Dialect: Shell}
	h.Observe([]byte("shell# "))
	h.Input([]byte("private-value\x7f"))
	if got := h.Input([]byte("\r")); len(got) != 1 || got[0] != (HistoryEntry{Unrecognized: true}) {
		t.Fatalf("edited line missing content-free receipt: %#v", got)
	}
	h.Observe([]byte("\r\nshell# "))
	if got := h.Input([]byte("uptime\rsecond-private-value\r")); len(got) != 1 || got[0] != (HistoryEntry{Unrecognized: true}) {
		t.Fatalf("composed submission missing content-free receipt: %#v", got)
	}
}

func TestRouterOSFormattedPromptRecordsEditedSubmission(t *testing.T) {
	h := EchoHistory{Dialect: RouterOS}
	h.Observe([]byte("\r\n\x1b[32m[reader@router]\x1b["))
	h.Observe([]byte("0m > \x1b[K\x1b[?25h"))
	if got := h.Input([]byte("extra\x7f/system resource print\r")); len(got) != 1 || got[0] != (HistoryEntry{Unrecognized: true}) {
		t.Fatalf("formatted prompt lost the edited submission: %#v", got)
	}
	h.Observe([]byte("\r\n\x1b[31mPassword: \x1b[0m"))
	if got := h.Input([]byte("secret-without-echo\r")); len(got) != 0 {
		t.Fatal("password prompt produced a receipt")
	}
}
