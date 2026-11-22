package routerssh

import (
	"context"
	"errors"
	"log"
	"net"
	"net/netip"
	"os/exec"
	"syscall"
	"time"

	"infradesktop/internal/adapters/cpeweb"
	"infradesktop/internal/modules/equipment"
)

type webFallbackAttempt struct {
	cpeweb.Attempt
	initial       equipment.Code
	ping, sshPort string
}

func (a *webFallbackAttempt) record(open equipment.Code, started time.Time) {
	log.Printf("routerssh radio event=cpe_web open=%s initial=%s ping=%q port22=%q https=%q port=%d "+
		"form=%q login=%q parse=%q http_status=%d ms=%d bytes=%d",
		open, a.initial, a.ping, a.sshPort, a.HTTPSProbe, a.Port, a.Form, a.Login, a.Parse,
		a.HTTPStatus, time.Since(started).Milliseconds(), a.Bytes)
}

func (a Adapter) readRadioWeb(ctx context.Context, target radioOpenTarget,
	sshCode, initial equipment.Code) (*equipment.RadioReading, equipment.Code) {
	d, guard := target.device, target.check
	if a.Registry == nil || !allowsCPEWeb(d, sshCode) {
		return nil, sshCode
	}
	ip, err := netip.ParseAddr(d.Address)
	if err != nil || ip.Zone() != "" || ip.IsMulticast() || ip.IsUnspecified() {
		return nil, sshCode
	}
	entry := a.Registry.entryFor(registryDeviceKey(d))
	if entry == nil || !entry.webMu.TryLock() {
		return nil, sshCode
	}
	defer entry.webMu.Unlock()
	if code := guard(); code != equipment.OK {
		return nil, code
	}
	attempt := webFallbackAttempt{initial: initial}
	defer attempt.record(sshCode, time.Now())
	if !attempt.reachableWithoutSSH(ctx, ip) {
		return nil, sshCode
	}
	reading, code := cpeweb.Read(ctx, ip.String(), target.user, target.secret, guard, &attempt.Attempt)
	if code == equipment.Unavailable || code == equipment.RadioCodeUnsupported {
		return nil, sshCode
	}
	return reading, code
}

func allowsCPEWeb(d equipment.Device, failure equipment.Code) bool {
	if d.Role != equipment.RoleCPE || d.Port != 22 || d.Fingerprint == "" {
		return false
	}
	if d.LastAttempt != nil && d.LastAttempt.Code == equipment.TrustChanged {
		return false
	}
	return failure == equipment.RadioCodeConnectFailed || failure == equipment.RadioCodeDeadlineExceeded
}

func (a *webFallbackAttempt) reachableWithoutSSH(ctx context.Context, ip netip.Addr) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pinger := exec.CommandContext(probeCtx, "/usr/bin/ping", "-n", "-c", "1", "-W", "1", "--", ip.String())
	if pinger.Run() != nil {
		a.ping = "failed"
		return false
	}
	a.ping = "ok"
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", netip.AddrPortFrom(ip, 22).String())
	if err == nil {
		a.sshPort = "open"
		conn.Close()
		return false
	}
	var timeout net.Error
	switch {
	case ctx.Err() != nil:
		a.sshPort = "cancelled"
	case errors.Is(err, syscall.ECONNREFUSED):
		a.sshPort = "refused"
		return true
	case errors.As(err, &timeout) && timeout.Timeout():
		a.sshPort = "timeout"
		return true
	default:
		a.sshPort = "failed"
	}
	return false
}
