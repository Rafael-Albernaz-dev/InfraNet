package storage

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"infradesktop/internal/modules/equipment"
)

const (
	companyBatchLimit     = 256
	companyBatchCoalesce  = 5 * time.Millisecond
	companyBatchAdmission = time.Second
)

type companyWriteResult struct {
	code equipment.Code
	err  error
}

type companyWrite struct {
	run          func(context.Context, *Store, *companyWriteTx) companyWriteResult
	done         chan companyWriteResult
	presence     bool
	readDeviceID string
}

type companyBatch struct {
	mu         sync.Mutex
	queued     []companyWrite
	space      chan struct{}
	running    bool
	stopped    bool
	discarded  atomic.Uint64
	durability companyBatchDurability
}

type companyBatchDurability struct {
	queuedSince   time.Time
	writingSince  time.Time
	writing       int
	maxPending    int
	maxPendingAge time.Duration
}

func (s *Store) submitCompanyWrite(ctx context.Context, company string, request companyWrite) companyWriteResult {
	admission, cancel := context.WithTimeout(ctx, companyBatchAdmission)
	defer cancel()
	state := s.findCompanyIO(admission, company)
	if state == nil {
		if admission.Err() != nil {
			return companyWriteResult{code: equipment.Unavailable}
		}
		return companyWriteResult{code: equipment.Changed}
	}
	request.done = make(chan companyWriteResult, 1)
	if code := state.enqueue(admission, request); code != equipment.OK {
		return companyWriteResult{code: code}
	}
	// After admission, report the outcome of the durable transaction.
	return <-request.done
}

func (state *companyIO) enqueue(ctx context.Context, request companyWrite) equipment.Code {
	batch := &state.batch
	for {
		batch.mu.Lock()
		if batch.stopped {
			batch.mu.Unlock()
			return equipment.Changed
		}
		if ctx.Err() != nil {
			batch.mu.Unlock()
			batch.countDiscard()
			return equipment.Unavailable
		}
		if len(batch.queued) < companyBatchLimit {
			state.enqueueLocked(request)
			batch.mu.Unlock()
			return equipment.OK
		}
		if batch.space == nil {
			batch.space = make(chan struct{})
		}
		wait := batch.space
		batch.mu.Unlock()
		select {
		case <-ctx.Done():
			batch.countDiscard()
			return equipment.Unavailable
		case <-wait:
		}
	}
}

func (state *companyIO) enqueueLocked(request companyWrite) {
	b := &state.batch
	if len(b.queued) == 0 {
		b.durability.queuedSince = time.Now()
	}
	b.queued = append(b.queued, request)
	b.durability.maxPending = max(b.durability.maxPending, len(b.queued)+b.durability.writing)
	if !b.running {
		b.running = true
		time.AfterFunc(companyBatchCoalesce, state.flushScheduled)
	}
}

func (state *companyIO) flushScheduled() {
	for state.flushOnce() && state.batch.hasNext() {
		// Requests already waiting form the next group without another coalescing delay.
	}
}

func (state *companyIO) flushOnce() bool {
	unit, unlock := state.owner.lockCompanyWriter(context.Background(), state.company)
	defer unlock()
	if unit.activeIO.Load() != state {
		return false
	}
	unit.observe("pp-phase-lock-end")
	if err := unit.flushCompanyWrites(&state.batch); err != nil {
		log.Printf("company collection batch failed: %v", err)
	}
	return true
}

func (b *companyBatch) hasNext() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = !b.stopped && len(b.queued) != 0
	return b.running
}

func (b *companyBatch) stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped = true
	b.signalSpaceLocked()
}

func (b *companyBatch) take() []companyWrite {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.signalSpaceLocked()
	writes := b.queued
	b.queued = nil
	b.durability.writing, b.durability.writingSince = len(writes), b.durability.queuedSince
	return writes
}

func (b *companyBatch) signalSpaceLocked() {
	if b.space != nil {
		close(b.space)
		b.space = nil
	}
}

func (b *companyBatch) finished() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.durability.maxPendingAge = max(b.durability.maxPendingAge, time.Since(b.durability.writingSince))
	b.durability.writing = 0
}

func (b *companyBatch) countDiscard() {
	if total := b.discarded.Add(1); total&(total-1) == 0 {
		log.Printf("company collection queue admission expired discarded=%d", total)
	}
}
