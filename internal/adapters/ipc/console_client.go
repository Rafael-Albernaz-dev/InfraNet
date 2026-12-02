package ipc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"infradesktop/internal/modules/foundation"
)

type ConsoleClient struct {
	conn    net.Conn
	mu      sync.Mutex
	reading sync.Mutex
}

func (c *AccountClient) OpenTerminal(
	ctx context.Context, profile, activation string, start TerminalStart,
) (*ConsoleClient, foundation.Code) {
	return c.openScopedConsole(ctx, profile, activation, consoleHello{Terminal: &start})
}

func (c *AccountClient) OpenPing(ctx context.Context, profile, activation string, start PingStart) (*ConsoleClient, foundation.Code) {
	return c.openScopedConsole(ctx, profile, activation, consoleHello{Ping: &start})
}

func (c *AccountClient) openScopedConsole(
	ctx context.Context, profile, activation string, hello consoleHello,
) (*ConsoleClient, foundation.Code) {
	active := c.accountState()
	if active.ctx.Err() != nil {
		return nil, foundation.ProfileChanged
	}
	query := active.query
	if query.session == "" {
		return nil, foundation.Unauthenticated
	}
	if profile != query.profile || activation != query.activation {
		return nil, foundation.ProfileChanged
	}
	hello.Revision, hello.Session, hello.Profile, hello.Activation = ProductRevision, query.session, profile, activation
	client, code := c.openConsole(ctx, hello)
	if active.ctx.Err() != nil {
		if client != nil {
			client.Close()
		}
		return nil, foundation.ProfileChanged
	}
	return client, code
}

func (c *AccountClient) openConsole(ctx context.Context, hello consoleHello) (*ConsoleClient, foundation.Code) {
	ctx, cancel := context.WithTimeout(ctx, Budget)
	defer cancel()
	transport := c.transport
	if transport.relay != nil {
		return transport.relay.openConsole(ctx, hello)
	}
	capability, err := readCapability(transport.dir, transport.uid)
	if err != nil {
		return nil, foundation.Unavailable
	}
	hello.Capability = capability
	path := filepath.Join(transport.dir, consoleSocket)
	// ignored: the socket file only needs to pass owner and mode validation.
	if _, err := privateFile(path, transport.uid, os.ModeSocket); err != nil {
		return nil, foundation.Unavailable
	}
	raw, err := (&net.Dialer{}).DialContext(ctx, "unix", path)
	if err != nil {
		return nil, foundation.Unavailable
	}
	conn, ok := raw.(*net.UnixConn)
	if !ok {
		raw.Close()
		return nil, foundation.Unavailable
	}
	client := &ConsoleClient{conn: conn}
	remote, err := peerUID(conn)
	if err != nil || remote != transport.uid {
		client.Close()
		return nil, foundation.Denied
	}
	if code := client.handshake(ctx, hello); code != foundation.OK {
		client.Close()
		return nil, code
	}
	return client, foundation.OK
}

func (c *ConsoleClient) handshake(ctx context.Context, hello consoleHello) foundation.Code {
	if deadline, ok := ctx.Deadline(); !ok || c.conn.SetDeadline(deadline) != nil {
		return foundation.Unavailable
	}
	if err := writeFrame(c.conn, hello); err != nil {
		return foundation.Unavailable
	}
	event, err := c.Next()
	if err != nil {
		return foundation.Unavailable
	}
	if event.Kind != "accepted" {
		if event.Code != "" {
			return event.Code
		}
		return foundation.Unavailable
	}
	if err := c.conn.SetDeadline(time.Time{}); err != nil {
		return foundation.Unavailable
	}
	return foundation.OK
}

func (c *ConsoleClient) Next() (ConsoleEvent, error) {
	c.reading.Lock()
	defer c.reading.Unlock()
	var event ConsoleEvent
	body, err := readFrame(c.conn)
	if err != nil {
		return event, err
	}
	err = strict(body, &event)
	return event, err
}

func (c *ConsoleClient) Send(input ConsoleInput) error {
	if !validConsoleInput(input) {
		return errProtocol
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(Budget)); err != nil {
		return err
	}
	return writeFrame(c.conn, input)
}

func (c *ConsoleClient) Close() { c.conn.Close() }
