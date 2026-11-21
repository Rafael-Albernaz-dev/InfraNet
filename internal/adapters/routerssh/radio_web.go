package routerssh

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os/exec"
	"syscall"
	"time"

	"infradesktop/internal/adapters/cpeweb"
	"infradesktop/internal/modules/equipment"
)

type webRadioCredential struct{ user, password string }

func (a Adapter) readRadioWeb(ctx context.Context, d equipment.Device, credential webRadioCredential,
	sshCode equipment.Code, guard func() equipment.Code) (*equipment.RadioReading, equipment.Code) {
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
	if !cpeIsReachableWithoutSSH(ctx, ip) {
		return nil, sshCode
	}
	reading, code := cpeweb.Read(ctx, ip.String(), credential.user, credential.password, guard)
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

func cpeIsReachableWithoutSSH(ctx context.Context, ip netip.Addr) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pinger := exec.CommandContext(probeCtx, "/usr/bin/ping", "-n", "-c", "1", "-W", "1", "--", ip.String())
	if pinger.Run() != nil {
		return false
	}
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", netip.AddrPortFrom(ip, 22).String())
	if err == nil {
		conn.Close()
		return false
	}
	var timeout net.Error
	return ctx.Err() == nil && (errors.Is(err, syscall.ECONNREFUSED) || errors.As(err, &timeout) && timeout.Timeout())
}
