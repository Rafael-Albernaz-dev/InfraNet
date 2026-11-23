// Package routerssh owns fixed read-only RouterOS SSH commands and parsing.
package routerssh

import (
	"bytes"
	"context"
	"errors"
	"infradesktop/internal/adapters/routerssh/internal/routeros"
	"infradesktop/internal/modules/equipment"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const MaxOutput = 512 * 1024

var errLimit = errors.New("output limit")

type Adapter struct{ Registry *Registry }
type outputBudget struct {
	measureFirst bool
	firstByte    time.Time
	maximum      int
	mu           sync.Mutex
	n            int
	limit        int
	overflow     bool
	conn         net.Conn
}
type limitedOutput struct {
	budget     *outputBudget
	onOverflow func()
	buf        bytes.Buffer
}

func (w *limitedOutput) Write(b []byte) (int, error) {
	w.budget.mu.Lock()
	defer w.budget.mu.Unlock()
	if w.budget.measureFirst && w.budget.firstByte.IsZero() && len(b) != 0 {
		w.budget.firstByte = time.Now()
	}
	limit := MaxOutput
	if w.budget.maximum > 0 {
		limit = w.budget.maximum
	}
	if w.budget.limit > 0 && w.budget.limit < limit {
		limit = w.budget.limit
	}
	if w.budget.n+len(b) > limit {
		w.budget.overflow = true
		if w.onOverflow != nil {
			w.onOverflow()
		} else if w.budget.conn != nil {
			w.budget.conn.Close()
		}
		return 0, errLimit
	}
	w.budget.n += len(b)
	return w.buf.Write(b)
}
func timedOut(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return true
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return true
	}
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout()
}
func dial(ctx context.Context, d equipment.Device) (net.Conn, func(), equipment.Code) {
	return dialBudget(ctx, d, equipment.QueryBudget)
}
func dialBudget(ctx context.Context, d equipment.Device, budget time.Duration) (net.Conn, func(), equipment.Code) {
	if budget <= 0 || budget > equipment.PingWindowBudget {
		return nil, func() {}, equipment.Invalid
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	conn, e := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(d.Address, strconv.Itoa(d.Port)))
	if e != nil {
		expired := timedOut(ctx, e)
		cancel()
		if expired {
			return nil, func() {}, "DEADLINE_EXCEEDED"
		}
		return nil, func() {}, "CONNECT_FAILED"
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	return conn, func() { stop(); cancel(); conn.Close() }, equipment.OK
}
func permissionDiagnostic(output string) bool {
	for _, line := range routeros.Lines(output) {
		line = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(line)), "failure: ")
		switch line {
		case "not enough permissions", "not enough permissions (9)", "permission denied":
			return true
		}
	}
	return false
}
func (Adapter) Inspect(ctx context.Context, d equipment.Device) (string, equipment.Code) {
	conn, done, c := dial(ctx, d)
	if c != equipment.OK {
		return "", c
	}
	defer done()
	result, code := connectSSH(ctx, conn, connDialSpec{device: d, user: "infradesktop-host-key-inspection"}, true)
	return result.fingerprint, code
}
