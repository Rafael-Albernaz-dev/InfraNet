package ipc

import (
	"context"
	"io"
	"net"

	"infradesktop/internal/modules/foundation"
)

func (c *collectorClient) openConsole(ctx context.Context, hello consoleHello) (*ConsoleClient, foundation.Code) {
	process, err := c.endpoint.openStream()
	if err != nil {
		return nil, CollectorUnavailable
	}
	return openRelayConsole(ctx, hello, process)
}

func openRelayConsole(ctx context.Context, hello consoleHello, process collectorStream) (*ConsoleClient, foundation.Code) {
	stream, proxy := net.Pipe()
	go relayConsoleCopy(proxy, process)
	client := &ConsoleClient{conn: stream}
	if code := client.handshake(ctx, hello); code != foundation.OK {
		client.Close()
		if code == foundation.Unavailable {
			return nil, CollectorUnavailable
		}
		return nil, code
	}
	return client, foundation.OK
}

func relayConsoleCopy(conn net.Conn, process collectorStream) {
	defer func() {
		// ignored: the console observes SSH closure on its wire.
		_ = process.wait()
	}()
	defer process.cancel()
	defer conn.Close()
	go func() {
		// ignored: an EOF or closed pipe ends the command stream.
		_, _ = io.Copy(process.writer, conn)
		process.cancel()
	}()
	// ignored: an EOF or closed output ends the console stream.
	_, _ = io.Copy(conn, process.reader)
}
