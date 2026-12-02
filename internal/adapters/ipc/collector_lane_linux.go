package ipc

import (
	"context"
	"io"
)

func newRelayProcess(cancel context.CancelFunc, r io.ReadCloser, w io.WriteCloser, wait func() error) *relayProcess {
	p := &relayProcess{cancel: cancel, reader: r, writer: w, done: make(chan struct{}),
		write: make(chan struct{}, 1), pending: make(map[string]chan relayReply)}
	go func() {
		defer close(p.done)
		p.readReplies()
		p.cancel()
		// The framed reader detects transport failure and drains any final reply
		// before Wait closes the subprocess pipes.
		// ignored: IPC already observes the pipe closure and its response status.
		_ = wait()
	}()
	return p
}

func (l *collectorLane) process() (*relayProcess, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current != nil && !l.current.ended() {
		return l.current, nil
	}
	var err error
	l.current, err = l.connect()
	return l.current, err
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
	p, err := l.process()
	if err != nil {
		return Response{}, err
	}
	response, err := p.exchange(ctx, q)
	if err != nil {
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
	}
}

func (l *collectorLane) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if p := l.current; p != nil {
		p.cancel()
		<-p.done
		l.current = nil
	}
}

func (p *relayProcess) readReplies() {
	for {
		body, err := readFrameLimit(p.reader, MaxConfigFrame)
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
	waiter := make(chan relayReply, 1)
	p.mu.Lock()
	p.pending[q.RequestID] = waiter
	p.mu.Unlock()
	// Pipe writes can block when the peer stops reading. Closing this process
	// unblocks the writer and leaves all other relays available.
	stop := context.AfterFunc(ctx, p.cancel)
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
