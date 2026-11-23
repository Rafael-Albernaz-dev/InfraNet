package routerssh

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"log"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
)

var errInspect = errors.New("inspection complete before authentication")
var errHostKeyMismatch = errors.New("host key mismatch")
var errAuthorizationChanged = errors.New("authorization changed")

type sshHandshakeResult struct {
	*ssh.Client
	fingerprint string
	legacy      []string
	negotiated  []string
	inspect     SSHSnapshot
}

type sshHandshakeState struct {
	hostKeyOnce   sync.Once
	hostKey       ssh.PublicKey
	fingerprint   string
	authCode      equipment.Code
	passwordTried bool
}

type sshAuthorizationError struct{ code equipment.Code }

func (e sshAuthorizationError) Error() string { return "authorization changed" }

func config(user string) *ssh.ClientConfig {
	modern, fallback := ssh.SupportedAlgorithms(), ssh.InsecureAlgorithms()
	return &ssh.ClientConfig{
		User: user,
		Config: ssh.Config{
			KeyExchanges: append(modern.KeyExchanges, fallback.KeyExchanges...),
			Ciphers:      append(modern.Ciphers, fallback.Ciphers...),
			MACs:         append(modern.MACs, fallback.MACs...),
		},
		HostKeyAlgorithms: append(modern.HostKeys, fallback.HostKeys...),
		Timeout:           5 * time.Second,
	}
}

func connectSSH(
	ctx context.Context, conn net.Conn, spec connDialSpec, inspect bool,
) (sshHandshakeResult, equipment.Code) {
	defer func() { spec.secret = "" }()
	if !inspect && spec.device.Fingerprint == "" {
		return sshHandshakeResult{}, equipment.TrustRequired
	}
	state := sshHandshakeState{authCode: equipment.OK}
	cfg := config(spec.user)
	cfg.HostKeyCallback = state.verifyHostKey(spec.device, spec.check, inspect)
	if !inspect {
		state.configureAuthentication(cfg, &spec.secret, spec.check)
	}
	endpoint := net.JoinHostPort(spec.device.Address, strconv.Itoa(spec.device.Port))
	peer, channels, requests, err := ssh.NewClientConn(conn, endpoint, cfg)
	spec.secret = ""
	if !inspect {
		// The handshake has finished. Release the authentication closures.
		cfg.Auth, cfg.AuthCallback = nil, nil
	}
	if errors.Is(err, errInspect) {
		return sshHandshakeResult{fingerprint: state.fingerprint}, equipment.OK
	}
	if err != nil {
		return sshHandshakeResult{inspect: sshSnapshot(nil, state.hostKey, state.fingerprint)},
			state.classify(ctx, spec.device.ID, err)
	}
	negotiated := negotiatedAlgorithms(peer)
	if spec.device.ID != "" && len(negotiated) == 2 {
		log.Printf("routerssh conn event=negotiated device=%s kex=%s hostkey=%s",
			spec.device.ID, negotiated[0], negotiated[1])
	}
	return sshHandshakeResult{
		Client: ssh.NewClient(peer, channels, requests), fingerprint: state.fingerprint,
		legacy: legacyNegotiated(peer, state.hostKey), negotiated: negotiated,
		inspect: sshSnapshot(peer, state.hostKey, state.fingerprint),
	}, equipment.OK
}

func (s *sshHandshakeState) verifyHostKey(
	d equipment.Device, check func() equipment.Code, inspect bool,
) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		// The transport retains this callback for rekeying. Only the initial key
		// is published, while every callback validates the presented pin.
		s.hostKeyOnce.Do(func() {
			s.hostKey, s.fingerprint = key, fingerprint
		})
		if d.Fingerprint != "" && d.Fingerprint != fingerprint {
			log.Printf("routerssh conn event=key_changed device=%s stored=%s seen=%s type=%s",
				d.ID, fingerprintPrefix(d.Fingerprint), fingerprintPrefix(fingerprint), key.Type())
			return errHostKeyMismatch
		}
		if inspect {
			return errInspect
		}
		if check != nil {
			if code := check(); code != equipment.OK {
				return sshAuthorizationError{code: code}
			}
		}
		return nil
	}
}

func fingerprintPrefix(fingerprint string) string {
	digest := strings.TrimPrefix(fingerprint, "SHA256:")
	return digest[:min(8, len(digest))]
}

func (s *sshHandshakeState) checkAuthorization(check func() equipment.Code) error {
	if s.authCode == equipment.OK && check != nil {
		s.authCode = check()
	}
	if s.authCode != equipment.OK {
		return errAuthorizationChanged
	}
	return nil
}

func (s *sshHandshakeState) configureAuthentication(
	cfg *ssh.ClientConfig, secret *string, check func() equipment.Code,
) {
	cfg.Auth = []ssh.AuthMethod{
		ssh.PasswordCallback(func() (string, error) {
			if err := s.checkAuthorization(check); err != nil {
				return "", err
			}
			return *secret, nil
		}),
		ssh.KeyboardInteractive(func(_, _ string, prompts []string, _ []bool) ([]string, error) {
			if err := s.checkAuthorization(check); err != nil {
				return nil, err
			}
			answers := make([]string, len(prompts))
			for i := range answers {
				answers[i] = *secret
			}
			return answers, nil
		}),
	}
	cfg.AuthCallback = func(attempt *ssh.ClientAuthContext) (ssh.AuthMethod, error) {
		s.passwordTried = triedPassword(attempt.TriedMethods) || triedPassword(attempt.PartialSuccessMethods)
		if s.authCode != equipment.OK {
			return nil, errAuthorizationChanged
		}
		return nil, nil
	}
}

func triedPassword(methods []string) bool {
	return slices.Contains(methods, "password") || slices.Contains(methods, "keyboard-interactive")
}

func (s *sshHandshakeState) classify(ctx context.Context, deviceID string, err error) equipment.Code {
	var denied sshAuthorizationError
	switch {
	case s.authCode != equipment.OK:
		return s.authCode
	case errors.As(err, &denied):
		return denied.code
	case errors.Is(err, errHostKeyMismatch):
		return equipment.TrustChanged
	case ctx.Err() == context.Canceled:
		return equipment.Cancelled
	case timedOut(ctx, err):
		return equipment.RadioCodeDeadlineExceeded
	case strings.HasPrefix(strings.TrimPrefix(err.Error(), "ssh: handshake failed: "),
		"ssh: unable to authenticate, attempted methods "):
		if s.passwordTried {
			return equipment.RadioCodeRemoteAuthFailed
		}
		return equipment.RadioCodeSSHAuthMethodUnsupported
	}
	if reason := negotiationFailure(err, s.hostKey != nil); reason != "" {
		log.Printf("routerssh conn event=negotiation_failed device=%s reason=%s", deviceID, reason)
		return equipment.RadioCodeSSHNegotiationFailed
	}
	return equipment.RadioCodeSSHConnectionLost
}

func negotiationFailure(err error, hostSeen bool) string {
	var negotiation *ssh.AlgorithmNegotiationError
	if errors.As(err, &negotiation) {
		switch {
		case negotiation.What == "host key":
			return "hostkey"
		case strings.HasSuffix(negotiation.What, "cipher"):
			return "cipher"
		case strings.HasSuffix(strings.ToLower(negotiation.What), "mac"):
			return "mac"
		default:
			return "kex"
		}
	}
	errorText := strings.ToLower(err.Error())
	if strings.Contains(errorText, "keys are insecure") || strings.Contains(errorText, "rsa modulus") {
		return "rsa_size"
	}
	if !hostSeen {
		return "kex"
	}
	return ""
}

func legacyNegotiated(conn ssh.Conn, key ssh.PublicKey) []string {
	var legacy []string
	if bits := rsaHostKeyBits(key); bits > 0 && bits < 2048 {
		legacy = append(legacy, fmt.Sprintf("rsa-%d", bits))
	}
	if meta, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
		selected, fallback := meta.Algorithms(), ssh.InsecureAlgorithms()
		legacy = appendLegacy(legacy, fallback.KeyExchanges, selected.KeyExchange)
		legacy = appendLegacy(legacy, fallback.HostKeys, selected.HostKey)
		legacy = appendLegacy(legacy, fallback.Ciphers, selected.Read.Cipher, selected.Write.Cipher)
		legacy = appendLegacy(legacy, fallback.MACs, selected.Read.MAC, selected.Write.MAC)
	}
	return legacy
}

func appendLegacy(legacy, fallback []string, algorithms ...string) []string {
	for _, algorithm := range algorithms {
		if slices.Contains(fallback, algorithm) && !slices.Contains(legacy, algorithm) {
			legacy = append(legacy, algorithm)
		}
	}
	return legacy
}

func rsaHostKeyBits(key ssh.PublicKey) int {
	if cert, ok := key.(*ssh.Certificate); ok {
		key = cert.Key
	}
	cryptoKey, ok := key.(ssh.CryptoPublicKey)
	if !ok {
		return 0
	}
	publicKey, ok := cryptoKey.CryptoPublicKey().(*rsa.PublicKey)
	if !ok {
		return 0
	}
	return publicKey.N.BitLen()
}

func negotiatedAlgorithms(conn ssh.Conn) []string {
	if meta, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
		selected := meta.Algorithms()
		return []string{selected.KeyExchange, selected.HostKey}
	}
	return nil
}
