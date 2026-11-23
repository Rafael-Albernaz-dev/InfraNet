package routerssh

import (
	"context"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pppoe"
	"log"
	"net"
	"regexp"
	"strings"
	"time"
)

func (a Adapter) readPingWindow(ctx context.Context, req equipment.PPReadRequest) (*equipment.PPReadResult, equipment.Code) {
	if req.Target == nil || req.Target.Ping == nil {
		return nil, equipment.Invalid
	}
	target := req.Target.Ping
	// ignored: validate the command before opening SSH; rebuild after the prelude.
	if _, ok := windowCommand(target); !ok {
		return nil, equipment.ObservationIncompatible
	}
	connection, code := a.openPPConnection(ctx, req.Device, req.User, req.Secret, req.Check, equipment.PingWindowBudget)
	req.Secret = ""
	if code != equipment.OK {
		return nil, code
	}
	defer connection.close()
	if !target.FromAP {
		if code = checkPingWindowContext(connection, target); code != equipment.OK {
			return nil, code
		}
	}
	if code = req.Check(); code != equipment.OK {
		return nil, code
	}
	command, ok := windowCommand(target)
	if !ok {
		return nil, equipment.ObservationIncompatible
	}
	window := &pppoe.PingWindow{Started: time.Now()}
	code = connection.stream(command, func(line string) equipment.Code { return publishPingWindowLine(req, window, line) })
	if target.FromAP {
		log.Printf("routerssh ap_ping event=complete elapsed_ms=%d probes=%d code=%s",
			time.Since(window.Started).Milliseconds(), len(window.Rows), code)
	}
	result, measured := ppMeasureRead(window.Result(time.Now()))
	if code == equipment.OK {
		code = measured
	}
	if code == equipment.OK && len(window.Rows) == 0 {
		code = equipment.Partial
	}
	return result, code
}

func windowCommand(target *equipment.PPPingTarget) (string, bool) {
	if !target.FromAP {
		return pppoeparse.BuildPingWindowCommand(target)
	}
	address, ok := equipment.PPPingAddress(target.Row)
	if !ok {
		return "", false
	}
	return "/ping address=" + address + " interval=1s", true
}
func checkPingWindowContext(connection *ppConnection, target *equipment.PPPingTarget) equipment.Code {
	prelude := pppoeparse.PDPingContextV7
	family := target.Observation.Provenance.Family
	if family == equipment.RouterFamilyV6 {
		prelude = pppoeparse.PDPingContextV6
	}
	text, code := connection.run(prelude)
	if code != equipment.OK {
		return code
	}
	if !pppoeparse.PingContextSafe(family, text) {
		return "PING_CONTEXT_UNAVAILABLE"
	}
	return equipment.OK
}
func publishPingWindowLine(req equipment.PPReadRequest, window *pppoe.PingWindow, line string) equipment.Code {
	if window.Expired(time.Now()) {
		return equipment.RadioCodeDeadlineExceeded
	}
	clean := strings.TrimSpace(line)
	if strings.HasPrefix(clean, "E\t") {
		return logPingRefusal(req.Device, strings.TrimPrefix(clean, "E\t"))
	}
	if isPingWindowMetaLine(clean) {
		return equipment.OK
	}
	probe, ok := pppoeparse.ParsePingWindowLine(clean, req.Target.Ping.Row.Address)
	if !ok {
		log.Printf("routerssh ping event=line_skipped device=%s fields=%d shape=%s",
			registryDeviceKey(req.Device), len(strings.Fields(clean)), sanitizePingLineShape(clean, req.Target.Ping.Row))
		return equipment.OK
	}
	if req.Target.Ping.FromAP {
		if code := req.Check(); code != equipment.OK {
			return code
		}
	}
	if code := window.Add(clean, probe); code != equipment.OK {
		return code
	}
	result, code := ppMeasureRead(window.Result(time.Now()))
	if code != equipment.OK {
		return code
	}
	if req.Target.Ping.FromAP && probe.Sequence < 3 {
		logAPPingProbe(probe)
	}
	if req.Publish == nil {
		return equipment.OK
	}
	return req.Publish(result)
}

func logAPPingProbe(probe equipment.PDPingProbe) {
	if probe.RTT != nil {
		log.Printf("routerssh ap_ping event=probe seq=%d rtt_ms=%.3f", probe.Sequence, float64(*probe.RTT)/float64(time.Millisecond))
		return
	}
	log.Printf("routerssh ap_ping event=probe seq=%d rtt_ms=unavailable", probe.Sequence)
}

var pingShapeIPv4 = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

func sanitizePingLineShape(line string, row equipment.PPRow) string {
	s := pingShapeIPv4.ReplaceAllStringFunc(line, func(match string) string {
		if net.ParseIP(match) != nil {
			return "A.B.C.D"
		}
		return match
	})
	if row.Address != "" {
		s = strings.ReplaceAll(s, row.Address, "A.B.C.D")
	}
	s = maskPingShapeSecret(s, row.Login, "<login>")
	s = maskPingShapeSecret(s, row.Client, "<client>")
	var b strings.Builder
	b.Grow(min(len(s), 80))
	count := 0
	for _, r := range s {
		if count >= 80 {
			break
		}
		switch {
		case r >= '0' && r <= '9':
			b.WriteByte('9')
		case r < ' ' || r >= 0x7f:
			b.WriteByte('_')
		default:
			b.WriteRune(r)
		}
		count++
	}
	return b.String()
}

func maskPingShapeSecret(line, secret, placeholder string) string {
	if secret == "" || allASCIIPingDigits(secret) {
		return line
	}
	if len(secret) == 1 && line != secret {
		return line
	}
	return strings.ReplaceAll(line, secret, placeholder)
}

func allASCIIPingDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

func isPingWindowMetaLine(clean string) bool {
	for _, prefix := range []string{"SEQ ", "sent=", "received=", "packet-loss=", "min-rtt=", "avg-rtt=", "max-rtt="} {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}

func logPingRefusal(d equipment.Device, reason string) equipment.Code {
	safeReason := sanitizePingReason(reason)
	log.Printf("routerssh ping event=refused device=%s reason=%s", registryDeviceKey(d), safeReason)
	switch reason {
	case "context":
		return "PING_CONTEXT_UNAVAILABLE"
	case "session":
		return "PING_SESSION_CHANGED"
	default:
		return equipment.Partial
	}
}

func sanitizePingReason(reason string) string {
	var b strings.Builder
	for i := 0; i < len(reason) && b.Len() < 32; i++ {
		c := reason[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}
