package ipc

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
)

var collectorHostName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.:-]{0,252}$`)
var registeredCollectorID = regexp.MustCompile(`^[a-f0-9]{16}$`)

type CollectorEndpoint struct {
	Host, IdentityFile, KnownHostsFile string
	Port                               uint16
}

type collectorClient struct {
	command, priority *collectorLane
	reads             chan *collectorLane
	lanes             []*collectorLane
	endpoint          CollectorEndpoint
}

type collectorLane struct {
	connect func() (*relayProcess, error)
	mu      sync.Mutex
	current *relayProcess
	slots   chan struct{}
}

type relayProcess struct {
	cancel  context.CancelFunc
	reader  io.ReadCloser
	writer  io.WriteCloser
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

func newCollectorClient(endpoint CollectorEndpoint, connect func() (*relayProcess, error)) *collectorClient {
	c := &collectorClient{endpoint: endpoint, reads: make(chan *collectorLane, (CollectorRelayLanes-1)*collectorRelayInFlight)}
	c.command = c.addLane(connect, 1)
	c.priority = c.addLane(connect, collectorRelayInFlight)
	for range CollectorRelayLanes - 1 {
		lane := c.addLane(connect, collectorRelayInFlight)
		for range collectorRelayInFlight {
			c.reads <- lane
		}
	}
	return c
}

func (c *collectorClient) addLane(connect func() (*relayProcess, error), limit int) *collectorLane {
	lane := &collectorLane{connect: connect, slots: make(chan struct{}, limit)}
	c.lanes = append(c.lanes, lane)
	return lane
}

func (c *collectorClient) exchange(ctx context.Context, q Request) (Response, error) {
	switch {
	case collectorPriority(q.Op):
		return c.priority.exchange(ctx, q)
	case collectorParallelRead(q.Op) && c.reads != nil:
		select {
		case lane := <-c.reads:
			defer func() { c.reads <- lane }()
			return lane.exchange(ctx, q)
		case <-ctx.Done():
			return Response{}, ctx.Err()
		}
	default:
		return c.command.exchange(ctx, q)
	}
}

func (p *relayProcess) ended() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

func (endpoint CollectorEndpoint) connect() (*relayProcess, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "/usr/bin/ssh", endpoint.args()...)
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, errors.Join(err, in.Close())
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, errors.Join(err, in.Close(), out.Close())
	}
	return newRelayProcess(cancel, out, in, cmd.Wait), nil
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
