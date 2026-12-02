package ctxlock

import (
	"context"
	"testing"
)

type queuedContext struct {
	context.Context
	queued chan struct{}
}

func (ctx queuedContext) Done() <-chan struct{} {
	close(ctx.queued)
	return ctx.Context.Done()
}

func TestMutexAdmitsWaitersInOrderAfterCancellation(t *testing.T) {
	var mutex Mutex
	mutex.Lock()
	order := make(chan int, 3)
	enqueue := func(ctx context.Context, id int) {
		queued := make(chan struct{})
		go func() {
			if mutex.LockContext(queuedContext{Context: ctx, queued: queued}) {
				order <- id
				mutex.Unlock()
			} else {
				order <- -id
			}
		}()
		<-queued
	}
	enqueue(t.Context(), 1)
	cancelled, cancel := context.WithCancel(t.Context())
	defer cancel()
	enqueue(cancelled, 2)
	enqueue(t.Context(), 3)

	cancel()
	if got := <-order; got != -2 {
		t.Fatalf("cancelled waiter returned %d", got)
	}
	mutex.Unlock()
	for _, want := range []int{1, 3} {
		if got := <-order; got != want {
			t.Fatalf("admission order: got %d, want %d", got, want)
		}
	}
}
