package aidiag

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
)

const MCPBridgeFlag = "--bridge"

type MCPBridge struct {
	socket   string
	listener *net.UnixListener
	cancel   context.CancelFunc
	done     chan struct{}
}

func (s *MCPServer) ListenBridge(ctx context.Context) (*MCPBridge, error) {
	dir, err := os.MkdirTemp("", "infranet-mcp-")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "mcp.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, errors.Join(err, os.Remove(dir))
	}
	runCtx, cancel := context.WithCancel(ctx)
	bridge := &MCPBridge{socket: path, listener: listener, cancel: cancel, done: make(chan struct{})}
	go bridge.serve(runCtx, s)
	return bridge, nil
}

func (b *MCPBridge) Args() []string { return []string{MCPBridgeFlag, b.socket} }

func (b *MCPBridge) Close() error {
	b.cancel()
	<-b.done
	return os.Remove(filepath.Dir(b.socket))
}

func (b *MCPBridge) serve(ctx context.Context, server *MCPServer) {
	defer close(b.done)
	stop := context.AfterFunc(ctx, func() {
		// ignored: closing the listener unblocks AcceptUnix during shutdown.
		_ = b.listener.Close()
	})
	defer stop()
	for {
		conn, err := b.listener.AcceptUnix()
		if err != nil {
			return
		}
		serveMCPConnection(ctx, conn, server)
	}
}

func serveMCPConnection(ctx context.Context, conn *net.UnixConn, server *MCPServer) {
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() {
		// ignored: the connection may already have closed at provider exit.
		_ = conn.Close()
	})
	defer stop()
	// ignored: the CLI observes a closed stream and may reconnect.
	_ = server.Serve(ctx, conn, conn)
}

// RelayMCPBridge is the CLI-facing stdio transport. The desktop owns the tools
// and their collector connection for the entire query.
func RelayMCPBridge(path string, in io.Reader, out io.Writer) error {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	defer conn.Close()
	go func() {
		// ignored: EOF or closed connection is propagated via the pipe's shutdown.
		_, _ = io.Copy(conn, in)
		// ignored: half-close allows the final RPC response to be delivered.
		_ = conn.CloseWrite()
	}()
	// ignored: byte count is not part of the MCP protocol.
	_, err = io.Copy(out, conn)
	return err
}
