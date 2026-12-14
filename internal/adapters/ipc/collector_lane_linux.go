package ipc

import (
	"context"
	"errors"
	"io"
	"time"
)

// relayWriteGrace separates a stuck pipe from a request that merely expired.
const relayWriteGrace = 100 * time.Millisecond

func newRelayProcess(cancel context.CancelFunc, r io.ReadCloser, w io.WriteCloser, wait func() error) *relayProcess {
	p := &relayProcess{collectorStream: collectorStream{cancel: cancel, reader: r, writer: w, wait: wait}, done: make(chan struct{}),
		write: make(chan struct{}, 1), pending: make(map[string]chan relayReply)}
	go func() {
		defer close(p.done)
		p.readReplies()
		p.cancel()
		// The framed reader detects transport failure and drains any final reply
		// before Wait closes the subprocess pipes.
		// ignored: IPC already observes the pipe closure and its response status.
		_ = p.wait()
	}()
	return p
}

func (l *collectorLane) process(ctx context.Context) (*relayProcess, error) {
	l.mu.Lock()
	if current := l.current; current != nil && !current.ended() {
		l.mu.Unlock()
		return current, nil
	}
	if l.opening == nil {
		l.startOpening()
	}
	opening := l.opening
	l.mu.Unlock()
	select {
	case <-opening.done:
		return opening.process, opening.err
	case <-ctx.Done():
		return nil, collectorTransportError(CollectorUnavailable)
	}
}

// Caller holds l.mu. Establishing SSH has its own deadline and outlives any
// request that stops waiting for an available relay.
func (l *collectorLane) startOpening() {
	ctx, cancel := context.WithCancel(context.Background())
	opening := &relayOpening{done: make(chan struct{}), cancel: cancel}
	l.opening = opening
	go func() {
		defer close(opening.done)
		defer cancel()
		p, err := l.connect(ctx)
		if err != nil && ctx.Err() == nil && !errors.Is(err, collectorTransportError(CollectorRelayLimit)) {
			p, err = l.connect(ctx)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.opening != opening {
			if p != nil {
				p.cancel()
			}
			opening.err = collectorTransportError(CollectorUnavailable)
			return
		}
		opening.process, opening.err = p, err
		l.opening, l.current = nil, p
		if p != nil {
			go l.reopenOnClose(p)
		}
	}()
}

func (l *collectorLane) reopenOnClose(p *relayProcess) {
	<-p.done
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current == p && l.opening == nil {
		l.startOpening()
	}
}

func (l *collectorLane) exchange(ctx context.Context, q Request) (Response, error) {
	select {
	case l.slots <- struct{}{}:
		defer func() { <-l.slots }()
	case <-ctx.Done():
		return Response{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	p, err := l.process(ctx)
	if err != nil {
		return Response{}, err
	}
	response, err := p.exchange(ctx, q)
	if err != nil && ctx.Err() == nil {
		l.invalidate(p)
		if readAuthorization(q.Op) && errors.Is(err, io.ErrClosedPipe) {
			return l.retryRead(ctx, q)
		}
	}
	return response, err
}

func (l *collectorLane) retryRead(ctx context.Context, q Request) (Response, error) {
	p, err := l.process(ctx)
	if err != nil {
		return Response{}, err
	}
	response, err := p.exchange(ctx, q)
	if err != nil && ctx.Err() == nil {
		l.invalidate(p)
	}
	return response, err
}

func (l *collectorLane) invalidate(failed *relayProcess) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current == failed {
		l.current = nil
		failed.cancel()
		if l.opening == nil {
			l.startOpening()
		}
	}
}

func (l *collectorLane) close() {
	l.mu.Lock()
	p, opening := l.current, l.opening
	l.current, l.opening = nil, nil
	l.mu.Unlock()
	if p != nil {
		p.cancel()
		<-p.done
	}
	if opening != nil {
		opening.cancel()
		<-opening.done
	}
}

func (p *relayProcess) readReplies() {
	for {
		body, err := readFrameLimit(p.reader, max(MaxConfigFrame, pulsePolicyFrame))
		if err != nil {
			return
		}
		reply := relayReply{size: len(body)}
		if strict(body, &reply.response) != nil || reply.response.Version != 1 {
			return
		}
		p.mu.Lock()
		waiter := p.pending[reply.response.RequestID]
		delete(p.pending, reply.response.RequestID)
		p.mu.Unlock()
		if waiter == nil {
			return
		}
		waiter <- reply
	}
}

func (p *relayProcess) send(ctx context.Context, q Request) (<-chan relayReply, error) {
	select {
	case p.write <- struct{}{}:
		defer func() { <-p.write }()
	case <-p.done:
		return nil, io.ErrClosedPipe
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	waiter := make(chan relayReply, 1)
	p.mu.Lock()
	p.pending[q.RequestID] = waiter
	p.mu.Unlock()
	// Pipe writes can block when the peer stops reading. Closing this process
	// unblocks the writer and leaves all other relays available. A deadline that
	// expires during a healthy write must not close it: the frame is on its way.
	written := make(chan struct{})
	defer close(written)
	stop := context.AfterFunc(ctx, func() {
		select {
		case <-written:
		case <-time.After(relayWriteGrace):
			p.cancel()
		}
	})
	defer stop()
	return waiter, writeFrameLimit(p.writer, q, clientFrameLimit(q.Op, false))
}

func (p *relayProcess) exchange(ctx context.Context, q Request) (Response, error) {
	waiter, err := p.send(ctx, q)
	if err != nil {
		return Response{}, err
	}
	select {
	case reply := <-waiter:
		return relayResponseFor(q, reply)
	case <-p.done:
		// The peer may close immediately after sending the final frame.
		select {
		case reply := <-waiter:
			return relayResponseFor(q, reply)
		default:
			return Response{}, io.ErrClosedPipe
		}
	case <-ctx.Done():
		return Response{}, ctx.Err()
	}
}

func relayResponseFor(q Request, reply relayReply) (Response, error) {
	if reply.size > clientFrameLimit(q.Op, true) || !validErrorDetailForOperation(q.Op, reply.response) {
		return Response{}, errProtocol
	}
	return reply.response, nil
}
