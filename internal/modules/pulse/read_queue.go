package pulse

// PendingCount returns how many device reads are currently in flight or waiting for a dial slot.
func (c *ReadCollector) PendingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return 0
	}
	n := 0
	for _, e := range c.entries {
		if e.busy {
			n++
		}
	}
	return n
}
