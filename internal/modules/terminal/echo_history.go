package terminal

import (
	"strings"
	"sync"
)

type HistoryEntry struct {
	Line         string
	Unrecognized bool
}

type promptEscape byte

const (
	promptText promptEscape = iota
	promptAfterEscape
	promptCSI
	promptControlString
	promptControlEnd
)

// EchoHistory only returns text confirmed at a normal prompt. Ambiguous
// submissions are counted without retaining their text.
type EchoHistory struct {
	Dialect   Dialect
	mu        sync.Mutex
	prompt    []byte
	line      []byte
	echoed    int
	ready     bool
	entered   bool
	uncertain bool
	escape    promptEscape
}

func (h *EchoHistory) Input(data []byte) []HistoryEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	var result []HistoryEntry
	composed := h.entered
	for _, b := range data {
		if !h.ready && !h.entered && !composed {
			break
		}
		if b == '\r' || b == '\n' {
			if h.uncertain || composed {
				result = append(result, HistoryEntry{Unrecognized: true})
			}
			if !composed {
				h.entered = len(h.line) != 0 && !h.uncertain
				h.ready, h.uncertain = false, false
			}
			composed = true
			continue
		}
		if !composed {
			h.trackInput(b)
		}
	}
	return result
}

func (h *EchoHistory) trackInput(b byte) {
	if h.entered || h.uncertain {
		return
	}
	if b >= ' ' && b < 127 && len(h.line) < MaxCommandBytes {
		h.line = append(h.line, b)
		return
	}
	clear(h.line)
	h.line = h.line[:0]
	h.uncertain = true
}

func (h *EchoHistory) Observe(data []byte) []HistoryEntry {
	h.mu.Lock()
	defer h.mu.Unlock()
	var entries []HistoryEntry
	for _, b := range data {
		if len(h.line) > 0 {
			if entry, ok := h.checkEcho(b); ok {
				entries = append(entries, entry)
			}
			continue
		}
		if !h.uncertain {
			h.observePrompt(b)
		}
	}
	return entries
}

func (h *EchoHistory) checkEcho(b byte) (HistoryEntry, bool) {
	if h.echoed < len(h.line) && b == h.line[h.echoed] {
		h.echoed++
		return HistoryEntry{}, false
	}
	entered := h.entered
	confirmed := entered && h.echoed == len(h.line) && (b == '\r' || b == '\n')
	var line string
	var ok bool
	if confirmed {
		line, ok = HistoryLine(h.Dialect, string(h.line))
	}
	h.reset()
	if entered && !confirmed {
		return HistoryEntry{Unrecognized: true}, true
	}
	if !entered {
		h.ready, h.uncertain = true, true
	}
	return HistoryEntry{Line: line}, ok
}

func (h *EchoHistory) observePrompt(b byte) {
	if h.skipPromptEscape(b) {
		return
	}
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

// Prompt styling can span reads. Keep control bytes out of prompt recognition
// while leaving echo matching conservative.
func (h *EchoHistory) skipPromptEscape(b byte) bool {
	switch h.escape {
	case promptAfterEscape:
		h.escape = promptText
		switch b {
		case '[':
			h.escape = promptCSI
		case ']', 'P', '^', '_':
			h.escape = promptControlString
		}
	case promptCSI:
		if b >= 0x40 && b <= 0x7e {
			h.escape = promptText
		}
	case promptControlString:
		if b == '\a' {
			h.escape = promptText
		} else if b == 0x1b {
			h.escape = promptControlEnd
		}
	case promptControlEnd:
		h.escape = promptControlString
		if b == '\\' {
			h.escape = promptText
		}
	case promptText:
		if b != 0x1b {
			return false
		}
		h.escape = promptAfterEscape
	}
	return true
}

func (h *EchoHistory) reset() {
	clear(h.line)
	clear(h.prompt)
	h.line = h.line[:0]
	h.prompt = h.prompt[:0]
	h.echoed = 0
	h.escape = promptText
	h.ready, h.entered, h.uncertain = false, false, false
}

// Finish reports a submitted line still waiting for echo when SSH ends.
func (h *EchoHistory) Finish() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	entered := h.entered
	h.reset()
	return entered
}
