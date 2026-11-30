package ipc

import (
	"context"
	"io"
	"net"

	"infradesktop/internal/modules/foundation"
)

func (c *collectorClient) openConsole(ctx context.Context, hello consoleHello) (*ConsoleClient, foundation.Code) {
	process, err := c.endpoint.connect()
	if err != nil {
		return nil, foundation.Unavailable
	}
	stream, proxy := net.Pipe()
	go relayConsoleCopy(proxy, process)
	client := &ConsoleClient{conn: stream}
	if code := client.handshake(ctx, hello); code != foundation.OK {
		client.Close()
		return nil, code
	}
	return client, foundation.OK
}

func relayConsoleCopy(conn net.Conn, process *relayProcess) {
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
