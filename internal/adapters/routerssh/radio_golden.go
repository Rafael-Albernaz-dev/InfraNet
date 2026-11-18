package routerssh

import (
	"infradesktop/internal/adapters/routerssh/radioparse"
	"sync"
)

var (
	radioGoldenMu    sync.Mutex
	radioGoldenSlots = map[string]*RadioGoldenCapture{}
)

// RadioGoldenCapture receives anonymized command output for a single device read.
type RadioGoldenCapture struct {
	deviceID string
	mu       sync.Mutex
	text     string
	hasText  bool
}

// BeginRadioGolden arms anonymized raw-output capture for deviceID until Close.
func BeginRadioGolden(deviceID string) *RadioGoldenCapture {
	c := &RadioGoldenCapture{deviceID: deviceID}
	radioGoldenMu.Lock()
	radioGoldenSlots[deviceID] = c
	radioGoldenMu.Unlock()
	return c
}

// Close disarms capture for this device if this handle is still active.
func (c *RadioGoldenCapture) Close() {
	if c == nil {
		return
	}
	radioGoldenMu.Lock()
	if radioGoldenSlots[c.deviceID] == c {
		delete(radioGoldenSlots, c.deviceID)
	}
	radioGoldenMu.Unlock()
}

// Result returns the last anonymized command output captured for the device.
func (c *RadioGoldenCapture) Result() (string, bool) {
	if c == nil {
		return "", false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text, c.hasText
}

func recordRadioGoldenOutput(deviceID, raw string) {
	if deviceID == "" || raw == "" {
		return
	}
	radioGoldenMu.Lock()
	slot := radioGoldenSlots[deviceID]
	radioGoldenMu.Unlock()
	if slot == nil {
		return
	}
	anon := radioparse.AnonymizeRadioGolden(raw)
	slot.mu.Lock()
	slot.text = anon
	slot.hasText = true
	slot.mu.Unlock()
}
