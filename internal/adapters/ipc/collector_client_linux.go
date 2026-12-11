package ipc

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"time"

	"infradesktop/internal/modules/foundation"
)

const relayReadyOp = "relay.ready"
const collectorConnectBudget = 3 * time.Second

type collectorTransportError foundation.Code

func (e collectorTransportError) Error() string { return string(e) }

var collectorHostName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.:-]{0,252}$`)
var registeredCollectorID = regexp.MustCompile(`^[a-f0-9]{16}$`)

type CollectorEndpoint struct {
	Host, IdentityFile, KnownHostsFile string
	Port                               uint16
}

type collectorClient struct {
	command, priority *collectorLane
	reads             chan struct{}
	readMu            sync.Mutex
	readFree          []*collectorLane
	lanes             []*collectorLane
	endpoint          CollectorEndpoint
}

type collectorLane struct {
	connect func(context.Context) (*relayProcess, error)
	mu      sync.Mutex
	current *relayProcess
	opening *relayOpening
	slots   chan struct{}
}

type relayOpening struct {
	done    chan struct{}
	cancel  context.CancelFunc
	process *relayProcess
	err     error
}

type collectorStream struct {
	cancel context.CancelFunc
	reader io.ReadCloser
	writer io.WriteCloser
	wait   func() error
}

type relayProcess struct {
	collectorStream
	done    chan struct{}
	write   chan struct{}
	mu      sync.Mutex
	pending map[string]chan relayReply
}

type relayReply struct {
	response Response
	size     int
}

func NewCollectorAccountClient(endpoint CollectorEndpoint, dir string, uid uint32) (*AccountClient, error) {
	if !collectorHostName.MatchString(endpoint.Host) || endpoint.IdentityFile == "" || endpoint.KnownHostsFile == "" {
		return nil, errUnsafe
	}
	client := NewAccountClient("", dir, uid)
	client.transport.relay = newCollectorClient(endpoint, endpoint.connect)
	return client, nil
}

func newCollectorClient(endpoint CollectorEndpoint, connect func(context.Context) (*relayProcess, error)) *collectorClient {
	c := &collectorClient{endpoint: endpoint, reads: make(chan struct{}, (CollectorRelayLanes-1)*collectorRelayInFlight)}
	c.command = c.addLane(connect, 1)
	c.priority = c.addLane(connect, collectorRelayInFlight)
	for range CollectorRelayLanes - 1 {
		lane := c.addLane(connect, collectorRelayInFlight)
		for range collectorRelayInFlight {
			c.readFree = append(c.readFree, lane)
			c.reads <- struct{}{}
		}
	}
	// Slots are taken from the end: with no warm relay, the first lane opens first.
	slices.Reverse(c.readFree)
	return c
}

func (c *collectorClient) addLane(connect func(context.Context) (*relayProcess, error), limit int) *collectorLane {
	lane := &collectorLane{connect: connect, slots: make(chan struct{}, limit)}
	c.lanes = append(c.lanes, lane)
	return lane
}

func (c *collectorClient) exchange(ctx context.Context, q Request) (Response, error) {
	switch {
	case collectorPriority(q.Op):
		return c.priority.exchange(ctx, q)
	case q.Op == "radio.ap-station-signals" && c.reads != nil:
		select {
		case <-c.reads:
			return c.exchangeRead(ctx, q)
		default:
			return Response{Version: 1, RequestID: q.RequestID, Code: foundation.Busy}, nil
		}
	case collectorParallelRead(q.Op) && c.reads != nil:
		select {
		case <-c.reads:
			return c.exchangeRead(ctx, q)
		case <-ctx.Done():
			return Response{}, ctx.Err()
		}
	default:
		return c.command.exchange(ctx, q)
	}
}

func (c *collectorClient) exchangeRead(ctx context.Context, q Request) (Response, error) {
	c.readMu.Lock()
	last := len(c.readFree) - 1
	selected := c.warmReadSlot(last)
	lane := c.readFree[selected]
	c.readFree[selected] = c.readFree[last]
	c.readFree = c.readFree[:last]
	c.readMu.Unlock()
	defer func() {
		// Return a recently used slot ahead of unused SSH relays.
		c.readMu.Lock()
		c.readFree = append(c.readFree, lane)
		c.readMu.Unlock()
		c.reads <- struct{}{}
	}()
	return lane.exchange(ctx, q)
}

// Keep lazily opened lanes, and spread reads across the ready lanes to avoid
// placing small replies behind an already loaded writer.
func (c *collectorClient) warmReadSlot(last int) int {
	selected, highestFree := last, 0
	for i := last; i >= 0; i-- {
		lane := c.readFree[i]
		free := 0
		for _, slot := range c.readFree {
			if slot == lane {
				free++
			}
		}
		if free <= highestFree {
			continue
		}
		lane.mu.Lock()
		ready := lane.current != nil && !lane.current.ended()
		lane.mu.Unlock()
		if ready {
			selected, highestFree = i, free
		}
	}
	return selected
}

func (p *relayProcess) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (endpoint CollectorEndpoint) connect(ctx context.Context) (*relayProcess, error) {
	stream, err := endpoint.openStream()
	if err != nil {
		return nil, errors.Join(collectorTransportError(CollectorUnavailable), err)
	}
	p := newRelayProcess(stream.cancel, stream.reader, stream.writer, stream.wait)
	if err := p.awaitAdmission(ctx); err != nil {
		p.cancel()
		return nil, err
	}
	go p.keepRelayAlive(relayIdle / 3)
	return p, nil
}

func (p *relayProcess) keepRelayAlive(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-ticker.C:
			p.mu.Lock()
			idle := len(p.pending) == 0
			p.mu.Unlock()
			if idle && p.awaitAdmission(context.Background()) != nil {
				p.cancel()
				return
			}
		}
	}
}

func (p *relayProcess) awaitAdmission(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, collectorConnectBudget)
	defer cancel()
	id, err := RandomID()
	if err != nil {
		return err
	}
	reply, err := p.exchange(ctx, Request{Version: 1, RequestID: id, Op: relayReadyOp})
	if err != nil {
		return collectorTransportError(CollectorUnavailable)
	}
	// Previous collectors respond INVALID_REQUEST after admitting the relay.
	if reply.Code != foundation.OK && reply.Code != foundation.Invalid {
		return collectorTransportError(reply.Code)
	}
	return nil
}

func (endpoint CollectorEndpoint) openStream() (collectorStream, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "/usr/bin/ssh", endpoint.args()...)
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return collectorStream{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return collectorStream{}, errors.Join(err, in.Close())
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return collectorStream{}, errors.Join(err, in.Close(), out.Close())
	}
	return collectorStream{cancel: cancel, reader: out, writer: in, wait: cmd.Wait}, nil
}

func (ep CollectorEndpoint) args() []string {
	port := ep.Port
	if port == 0 {
		port = 22
	}
	const option = "-o"
	return []string{
		"-T", "-F", "/dev/null", "-l", "infranet-collector", "-p", strconv.FormatUint(uint64(port), 10),
		option, "BatchMode=yes", option, "IdentitiesOnly=yes", option, "ClearAllForwardings=yes",
		option, "ServerAliveInterval=5", option, "ServerAliveCountMax=3",
		option, "StrictHostKeyChecking=yes", option, "GlobalKnownHostsFile=/dev/null",
		option, "UserKnownHostsFile=" + ep.KnownHostsFile,
		"-i", ep.IdentityFile, "--", ep.Host, "relay",
	}
}
