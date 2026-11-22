package cpeweb

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Try TLS anonymously within the total web budget. Only an unreachable port
// or a timeout permits HTTP. A TLS protocol rejection is reported on HTTPS.
func webOrigin(ctx context.Context, ip netip.Addr, cfg *tls.Config, attempt *Attempt) (*url.URL, net.Conn) {
	probeCtx, cancel := context.WithTimeout(ctx, 650*time.Millisecond)
	defer cancel()
	https := netip.AddrPortFrom(ip, 443).String()
	host := strings.TrimSuffix(https, ":443")
	probe, err := (&tls.Dialer{Config: cfg}).DialContext(probeCtx, "tcp", https)
	attempt.Port, attempt.HTTPSProbe = 443, "ok"
	if err == nil {
		return &url.URL{Scheme: "https", Host: host}, probe
	}
	var timeout net.Error
	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		attempt.HTTPSProbe = "refused"
	case errors.As(err, &timeout) && timeout.Timeout():
		attempt.HTTPSProbe = "timeout"
	default:
		attempt.HTTPSProbe = "failed"
		return nil, nil
	}
	attempt.Port = 80
	return &url.URL{Scheme: "http", Host: host}, nil
}

func webTransport(cfg *tls.Config, probe net.Conn) *http.Transport {
	dialer := &net.Dialer{}
	tlsDialer := &tls.Dialer{NetDialer: dialer, Config: cfg}
	var first sync.Once
	return &http.Transport{
		DialContext: dialer.DialContext,
		DialTLSContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			var existing net.Conn
			first.Do(func() { existing = probe })
			if existing != nil {
				return existing, nil
			}
			return tlsDialer.DialContext(ctx, network, addr)
		},
	}
}
