package ipc

import (
	"context"
	"errors"
	"io"

	"infradesktop/internal/modules/equipment"
	"net"
	"os"
	"path/filepath"
)

const MaxConfigFrame = 6 * 1024 * 1024

// The policy screen projects the complete company, including group paths and
// per-field sources. The normal request and unrelated response caps stay small.
const pulsePolicyFrame = 32 * 1024 * 1024

func clientFrameLimit(op string, response bool) int {
	if response && op == equipment.ListPulsePoliciesOp {
		return pulsePolicyFrame
	}
	if response && (op == "config.export" || op == "inspect.atlas-preview") {
		return MaxConfigFrame
	}
	if response && largeResponse(op) {
		return MaxBrandFrame
	}
	if isImport(op) || op == "company.brand-set" || response && op == "company.brand-get" {
		return MaxBrandFrame
	}
	return MaxFrame
}

func largeResponse(op string) bool {
	return isTablePage(op) || isGroupOperation(op) || op == "config.compare" ||
		op == "collector.health" || isInspect(op) || isEvents(op) || isDeviceLog(op) || isAIDiag(op) || isMonitoringSeries(op)
}

func (c *Client) exchangeFrame(ctx context.Context, q Request) (Response, error) {
	if c.relay != nil {
		return c.relay.exchange(ctx, q)
	}
	bad := errors.New("invalid IPC response")
	if safeDir(c.dir, c.uid) != nil {
		return Response{}, bad
	}
	socket := filepath.Join(c.dir, "service.sock")
	if _, err := privateFile(socket, c.uid, os.ModeSocket); err != nil {
		return Response{}, bad
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return Response{}, bad
	}
	defer conn.Close()
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return Response{}, bad
	}
	uid, err := peerUID(uc)
	if err != nil || uid != c.uid {
		return Response{}, bad
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return Response{}, bad
	}
	return requestResponse(conn, conn, q)
}

func requestResponse(w io.Writer, r io.Reader, q Request) (Response, error) {
	bad := errors.New("invalid IPC response")
	if writeFrameLimit(w, q, clientFrameLimit(q.Op, false)) != nil {
		return Response{}, bad
	}
	body, err := readFrameLimit(r, uint32(clientFrameLimit(q.Op, true)))
	if err != nil {
		return Response{}, bad
	}
	var response Response
	if strict(body, &response) != nil || response.Version != 1 || response.RequestID != q.RequestID {
		return Response{}, bad
	}
	if !validErrorDetailForOperation(q.Op, response) {
		return Response{}, bad
	}
	return response, nil
}
