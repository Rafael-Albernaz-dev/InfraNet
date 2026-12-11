package ipc

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"
)

// slowPipe accepts every frame after a pause shorter than the write grace.
type slowPipe struct{ wrote chan struct{} }

func (w slowPipe) Write(b []byte) (int, error) {
	time.Sleep(relayWriteGrace / 5)
	select {
	case w.wrote <- struct{}{}:
	default:
	}
	return len(b), nil
}
func (slowPipe) Close() error { return nil }

func expiryProcess(t *testing.T, w io.WriteCloser) *relayProcess {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	r, peer := io.Pipe()
	context.AfterFunc(ctx, func() { peer.CloseWithError(io.EOF); w.Close() })
	t.Cleanup(cancel)
	return newRelayProcess(cancel, r, w, func() error { return nil })
}

func TestRelaySurvivesRequestThatExpiresWhileWriting(t *testing.T) {
	p := expiryProcess(t, slowPipe{make(chan struct{}, 1)})
	ctx, cancel := context.WithTimeout(t.Context(), relayWriteGrace/10)
	defer cancel()
	_, err := p.exchange(ctx, Request{Version: 1, RequestID: "expires", Op: "pppoe.read-start"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired request: %v", err)
	}
	expired, stop := context.WithCancel(t.Context())
	stop()
	for range 20 {
		if _, err := p.exchange(expired, Request{Version: 1, RequestID: "late", Op: "pppoe.read-cancel"}); err == nil {
			t.Fatal("expired request returned without error")
		}
	}
	select {
	case <-p.done:
		t.Fatal("an expired request closed the healthy relay")
	case <-time.After(2 * relayWriteGrace):
	}
}

func TestRelayClosesWhenPeerStopsReading(t *testing.T) {
	_, blocked := io.Pipe()
	p := expiryProcess(t, blocked)
	ctx, cancel := context.WithTimeout(t.Context(), relayWriteGrace/10)
	defer cancel()
	if _, err := p.exchange(ctx, Request{Version: 1, RequestID: "stuck", Op: "pppoe.read-start"}); err == nil {
		t.Fatal("stuck write returned without error")
	}
	select {
	case <-p.done:
	case <-time.After(10 * relayWriteGrace):
		t.Fatal("stuck relay stayed open")
	}
}
