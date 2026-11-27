package terminal

import (
	"testing"
)

func TestHistoryRequiresEchoAfterPromptBeforeRecording(t *testing.T) {
	h := EchoHistory{Dialect: Shell}
	h.Observe([]byte("shell# "))
	h.Input([]byte("passwd\r"))
	if got := h.Observe([]byte("passwd\r\nNew password: ")); len(got) != 1 || got[0] != "passwd" {
		t.Fatalf("missing echoed command: %v", got)
	}
	h.Input([]byte("secret-without-echo\r"))
	if got := h.Observe([]byte("\r\nRetype password: ")); len(got) != 0 {
		t.Fatal("password prompt entered the history")
	}
	h.Observe([]byte("\r\nshell# "))
	h.Input([]byte("uptime\r"))
	if got := h.Observe([]byte("uptime\r\nclock result\r\nshell# ")); len(got) != 1 || got[0] != "uptime" {
		t.Fatalf("history contains terminal output: %v", got)
	}
}
