package terminal

import (
	"strings"
	"sync"
)

// EchoHistory accepts a submitted line only when the remote terminal echoes
// the same bytes after a normal prompt. Blind input and screen redraws cannot
// be reconstructed reliably from SSH PTY traffic.
type EchoHistory struct {
	Dialect Dialect
	mu      sync.Mutex
	prompt  []byte
	line    []byte
	echoed  int
	ready   bool
	entered bool
}

func (h *EchoHistory) Input(data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, b := range data {
		if h.entered || !h.ready {
			return
		}
		switch {
		case b == '\r' || b == '\n':
			h.entered = len(h.line) != 0
			h.ready = false
		case b >= ' ' && b < 127 && len(h.line) < MaxCommandBytes:
			h.line = append(h.line, b)
		default:
			h.reset()
			return
		}
	}
}

func (h *EchoHistory) Observe(data []byte) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var lines []string
	for _, b := range data {
		if len(h.line) > 0 {
			if line, ok := h.checkEcho(b); ok {
				lines = append(lines, line)
			}
			continue
		}
		h.observePrompt(b)
	}
	return lines
}

func (h *EchoHistory) checkEcho(b byte) (string, bool) {
	if h.echoed < len(h.line) && b == h.line[h.echoed] {
		h.echoed++
		return "", false
	}
	var accepted string
	var ok bool
	if h.entered && h.echoed == len(h.line) && (b == '\r' || b == '\n') {
		accepted, ok = HistoryLine(h.Dialect, string(h.line))
	}
	h.reset()
	return accepted, ok
}

func (h *EchoHistory) observePrompt(b byte) {
	if b < ' ' || b >= 127 || len(h.prompt) >= 240 {
		clear(h.prompt)
		h.prompt = h.prompt[:0]
		h.ready = false
		return
	}
	h.prompt = append(h.prompt, b)
	line := string(h.prompt)
	if h.Dialect == RouterOS {
		h.ready = len(line) > 4 && line[0] == '[' && strings.Contains(line, "@") && strings.HasSuffix(line, "> ")
		return
	}
	h.ready = strings.HasSuffix(line, "# ") || strings.HasSuffix(line, "$ ")
	if h.ready && strings.Contains(strings.ToLower(line), "password") {
		h.ready = false
	}
}

func (h *EchoHistory) reset() {
	clear(h.line)
	clear(h.prompt)
	h.line = h.line[:0]
	h.prompt = h.prompt[:0]
	h.echoed = 0
	h.ready = false
	h.entered = false
}
