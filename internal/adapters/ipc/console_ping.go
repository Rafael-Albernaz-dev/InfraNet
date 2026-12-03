package ipc

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/icmpprobe"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func (p PingStart) valid() bool {
	if !access.ValidCompanyID(p.Device) {
		return false
	}
	if p.Row == "" {
		return p.Observation == "" && p.AP == "" && p.Session == nil
	}
	return p.Revision != 0 && access.ValidCompanyID(p.Observation) && access.ValidCompanyID(p.Row) &&
		(p.AP == "" && p.Session == nil || access.ValidCompanyID(p.AP))
}

func (s *consoleServer) startPing(parent context.Context, w *consoleWriter, scope consoleScope, ping PingStart) {
	ctx, cancel := context.WithTimeout(parent, equipment.PingWindowBudget)
	defer cancel()
	in := make(chan ConsoleInput)
	go receiveConsole(ctx, w, in, cancel)
	go func() {
		select {
		case <-ctx.Done():
		case <-in:
			cancel()
		}
	}()
	code := s.ping(ctx, w, scope, ping)
	s.recordCollectorSmokePing(scope, ping, code, w.pingReply)
	sendConsoleEnd(w, foundation.Code(code))
}

func (s *consoleServer) recordCollectorSmokePing(scope consoleScope, ping PingStart, code equipment.Code, received bool) {
	machine, collector := strings.CutPrefix(scope.account.Owner, "collector:")
	if !collector || s.daemon.collector == nil {
		return
	}
	check := SmokePingConcentrator
	if ping.Row == "" {
		check = SmokePingDevice
	} else if ping.AP != "" {
		check = SmokePingAP
	}
	passed := received && (code == equipment.OK || code == equipment.Cancelled || code == equipment.RadioCodeDeadlineExceeded)
	s.daemon.collector.smoke.record(collectorSmokeScope{machine, scope.account.Profile}, check, passed)
}

func (s *consoleServer) ping(ctx context.Context, w *consoleWriter, scope consoleScope, ping PingStart) equipment.Code {
	eq := s.daemon.equipment
	if eq == nil {
		return equipment.Unavailable
	}
	cmd := equipment.Command{UID: scope.uid, Scope: scope.account, ID: scope.device}
	if ping.Row != "" {
		return streamRemotePing(ctx, w, eq, cmd, ping)
	}
	cmd.Op = "inventory.get"
	view, code := eq.Handle(ctx, cmd)
	if code != equipment.OK || view.Device == nil {
		return code
	}
	d := view.Device
	addr, err := netip.ParseAddr(d.Address)
	if err != nil || addr.IsUnspecified() || addr.IsMulticast() || !equipment.CollectionActive(*d) {
		return equipment.Invalid
	}
	go s.watchPingScope(ctx, w, scope)
	code, w.pingReply = icmpprobe.StreamWindow(ctx, addr, w)
	return code
}

func (s *consoleServer) watchPingScope(ctx context.Context, w *consoleWriter, scope consoleScope) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.authorize(ctx, scope) != foundation.OK {
				// ignored: closing the wire cancels the only authorized subscriber.
				_ = w.conn.Close()
				return
			}
		}
	}
}

func streamRemotePing(ctx context.Context, w *consoleWriter, eq *equipment.Service, cmd equipment.Command, p PingStart) equipment.Code {
	updates, ok := eq.Handler.(equipment.PingObserver)
	if !ok {
		return equipment.Unavailable
	}
	cmd.Op = "pppoe.read-start"
	input := equipment.PPInput{DeviceID: p.Device, Revision: p.Revision, Scope: equipment.PingWindowScope,
		Operation: uuid.NewString(), ObservationID: p.Observation, RowIDs: []string{p.Row}, PingAP: p.AP, Session: p.Session}
	view, code := eq.HandlePP(ctx, cmd, input)
	if code != equipment.OK || view.Job == nil {
		return code
	}
	cmd.JobID = view.Job.ID
	defer cancelRemotePing(eq, cmd)
	return writeRemotePingUpdates(ctx, w, updates, cmd)
}

func cancelRemotePing(eq *equipment.Service, cmd equipment.Command) {
	ctx, cancel := context.WithTimeout(context.Background(), Budget)
	defer cancel()
	cmd.Op = "pppoe.read-cancel"
	// ignored: finishing or changing scope may already have cancelled the job.
	_, _ = eq.HandlePP(ctx, cmd, equipment.PPInput{JobID: cmd.JobID})
}

func writeRemotePingUpdates(ctx context.Context, w *consoleWriter, updates equipment.PingObserver, cmd equipment.Command) equipment.Code {
	offset, summary := 0, ""
	for {
		u := updates.WaitPing(ctx, cmd, offset)
		for _, row := range u.Rows {
			// ignored: A disconnected consumer makes output unneeded.
			if _, err := w.Write([]byte(row.Value + "\r\n")); err != nil {
				return equipment.Cancelled
			}
		}
		offset = u.Next
		if u.Summary != "" {
			summary = u.Summary
			var sent, received int
			if parsed, err := fmt.Sscanf(summary, "sent=%d received=%d", &sent, &received); err == nil && parsed == 2 && received > 0 {
				w.pingReply = true
			}
		}
		if u.Done {
			if summary != "" {
				// ignored: closing the window also removes the summary consumer.
				_, _ = w.Write([]byte("\r\n" + summary + "\r\n"))
			}
			return u.Code
		}
	}
}
