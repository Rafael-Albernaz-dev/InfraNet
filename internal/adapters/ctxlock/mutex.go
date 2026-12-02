// Package ctxlock provides lock admission that can end with a caller's context.
package ctxlock

import (
	"context"
	"sync"
)

// Mutex admits queued callers in arrival order. Its zero value is ready to use.
type Mutex struct {
	state       sync.Mutex
	held        bool
	first, last *waiter
}

type waiter struct {
	ready      chan struct{}
	prev, next *waiter
}

func (m *Mutex) enqueue(entry *waiter) {
	entry.prev = m.last
	if m.last == nil {
		m.first = entry
	} else {
		m.last.next = entry
	}
	m.last = entry
}

func (m *Mutex) remove(entry *waiter) {
	if entry.prev == nil {
		m.first = entry.next
	} else {
		entry.prev.next = entry.next
	}
	if entry.next == nil {
		m.last = entry.prev
	} else {
		entry.next.prev = entry.prev
	}
}

func (m *Mutex) LockContext(ctx context.Context) bool {
	m.state.Lock()
	if ctx.Err() != nil {
		m.state.Unlock()
		return false
	}
	if !m.held {
		m.held = true
		m.state.Unlock()
		return true
	}
	entry := &waiter{ready: make(chan struct{})}
	m.enqueue(entry)
	m.state.Unlock()

	select {
	case <-entry.ready:
		if ctx.Err() == nil {
			return true
		}
		m.Unlock()
	case <-ctx.Done():
		m.state.Lock()
		select {
		case <-entry.ready:
			// Unlock already transferred ownership to this caller.
			m.releaseLocked()
		default:
			m.remove(entry)
		}
		m.state.Unlock()
	}
	return false
}

func (m *Mutex) Lock() {
	m.LockContext(context.Background())
}

func (m *Mutex) Unlock() {
	m.state.Lock()
	defer m.state.Unlock()
	m.releaseLocked()
}

func (m *Mutex) releaseLocked() {
	if next := m.first; next != nil {
		m.remove(next)
		close(next.ready)
		return
	}
	m.held = false
}
