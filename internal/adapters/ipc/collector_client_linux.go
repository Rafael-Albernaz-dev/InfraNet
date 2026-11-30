package ipc

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"regexp"
	"strconv"
)

var collectorHostName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.:-]{0,252}$`)
var registeredCollectorID = regexp.MustCompile(`^[a-f0-9]{16}$`)

type CollectorEndpoint struct {
	Host, IdentityFile, KnownHostsFile string
	Port                               uint16
}

type collectorClient struct {
	endpoint CollectorEndpoint
	lock     chan struct{}
	current  *relayProcess
}

type relayProcess struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
	reader io.ReadCloser
	writer io.WriteCloser
	done   chan struct{}
}

func NewCollectorAccountClient(endpoint CollectorEndpoint, dir string, uid uint32) (*AccountClient, error) {
	if !collectorHostName.MatchString(endpoint.Host) || endpoint.IdentityFile == "" || endpoint.KnownHostsFile == "" {
		return nil, errUnsafe
	}
	client := NewAccountClient("", dir, uid)
	client.transport.relay = &collectorClient{endpoint: endpoint, lock: make(chan struct{}, 1)}
	return client, nil
}

func (c *collectorClient) exchange(ctx context.Context, q Request) (Response, error) {
	select {
	case c.lock <- struct{}{}:
		defer func() { <-c.lock }()
	case <-ctx.Done():
		return Response{}, ctx.Err()
	}
	if c.current == nil || c.current.ended() {
		var err error
		c.current, err = c.endpoint.connect()
		if err != nil {
			return Response{}, err
		}
	}
	p := c.current
	stop := context.AfterFunc(ctx, p.cancel)
	defer stop()
	r, err := requestResponse(p.writer, p.reader, q)
	if err != nil {
		p.cancel()
		c.current = nil
	}
	return r, err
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
	p := &relayProcess{cmd: cmd, cancel: cancel, reader: out, writer: in, done: make(chan struct{})}
	go p.wait()
	return p, nil
}

func (p *relayProcess) wait() {
	defer close(p.done)
	defer p.cancel()
	// A loopback transport shutdown is detected by the IPC reader and surfaced as unavailable.
	// ignored: the SSH process may exit normally on the other side after revocation.
	_ = p.cmd.Wait()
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
