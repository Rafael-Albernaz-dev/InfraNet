package sshfixture

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
)

const (
	ProfileCurve25519RSA        = "curve25519-rsa"
	ProfileDHGEXSHA256RSASHA256 = "dh-gex-sha256-rsa-sha2-256"
	ProfileDH14SHA1RSA          = "dh14-sha1-rsa"
	ProfileCurve25519LibSSHRSA  = "curve25519-libssh-rsa"
	ProfileCurve25519RSASHA256  = "curve25519-rsa-sha2-256"
	ProfileDH1SHA1RSA           = "dh1-sha1-rsa"
	ProfileV6Slow               = "v6-lento"
	ProfileKeyboardInteractive  = "teclado"
)

const kexCurve25519LibSSH = "curve25519-sha256@libssh.org"

type profileSpec struct {
	kex          string
	hostKeyAlgo  string
	ciphers      []string
	macs         []string
	keyboardOnly bool
	slowV6       bool
}

var (
	sharedRSAOnce sync.Once
	sharedRSAKey  *rsa.PrivateKey
	sharedRSAErr  error
)

var profileSpecs = map[string]profileSpec{
	ProfileCurve25519RSA: {
		kex:         ssh.KeyExchangeCurve25519,
		hostKeyAlgo: ssh.KeyAlgoRSA,
	},
	ProfileDHGEXSHA256RSASHA256: {
		kex:         ssh.KeyExchangeDHGEXSHA256,
		hostKeyAlgo: ssh.KeyAlgoRSASHA256,
	},
	ProfileDH14SHA1RSA: {
		kex:         ssh.InsecureKeyExchangeDH14SHA1,
		hostKeyAlgo: ssh.KeyAlgoRSA,
		ciphers:     []string{ssh.InsecureCipherAES128CBC},
		macs:        []string{ssh.HMACSHA1},
	},
	ProfileCurve25519LibSSHRSA: {
		kex:         kexCurve25519LibSSH,
		hostKeyAlgo: ssh.KeyAlgoRSA,
	},
	ProfileCurve25519RSASHA256: {
		kex:         ssh.KeyExchangeCurve25519,
		hostKeyAlgo: ssh.KeyAlgoRSASHA256,
	},
	ProfileDH1SHA1RSA: {
		kex:         ssh.InsecureKeyExchangeDH1SHA1,
		hostKeyAlgo: ssh.KeyAlgoRSA,
		ciphers:     []string{ssh.InsecureCipherAES128CBC},
		macs:        []string{ssh.HMACSHA1},
	},
	ProfileV6Slow: {
		kex:         ssh.InsecureKeyExchangeDH14SHA1,
		hostKeyAlgo: ssh.KeyAlgoRSA,
		ciphers:     []string{ssh.InsecureCipherAES128CBC},
		macs:        []string{ssh.HMACSHA1},
		slowV6:      true,
	},
	ProfileKeyboardInteractive: {
		kex:          ssh.KeyExchangeCurve25519,
		hostKeyAlgo:  ssh.KeyAlgoRSA,
		keyboardOnly: true,
	},
}

func resolveProfile(name string) (profileSpec, error) {
	if name == "" {
		return profileSpec{}, nil
	}
	spec, ok := profileSpecs[name]
	if !ok {
		return profileSpec{}, fmt.Errorf("unknown sshfixture profile %q", name)
	}
	return spec, nil
}

func fixtureRSAKey() (*rsa.PrivateKey, error) {
	sharedRSAOnce.Do(func() {
		sharedRSAKey, sharedRSAErr = rsa.GenerateKey(rand.Reader, 2048)
	})
	return sharedRSAKey, sharedRSAErr
}

func signerForProfile(spec profileSpec) (ssh.Signer, error) {
	if spec.hostKeyAlgo == "" {
		// ignored: public key is derived from the private key signer.
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		return ssh.NewSignerFromKey(key)
	}
	key, err := fixtureRSAKey()
	if err != nil {
		return nil, err
	}
	base, err := ssh.NewSignerFromKey(key)
	if err != nil {
		return nil, err
	}
	algoSigner, ok := base.(ssh.AlgorithmSigner)
	if !ok {
		return nil, fmt.Errorf("rsa signer lacks algorithm selection")
	}
	return ssh.NewSignerWithAlgorithms(algoSigner, []string{spec.hostKeyAlgo})
}

func applyProfileServerConfig(cfg *ssh.ServerConfig, spec profileSpec) {
	if spec.kex != "" {
		cfg.KeyExchanges = []string{spec.kex}
	}
	if len(spec.ciphers) > 0 {
		cfg.Ciphers = append([]string(nil), spec.ciphers...)
	}
	if len(spec.macs) > 0 {
		cfg.MACs = append([]string(nil), spec.macs...)
	}
}

func defaultV6SlowDelay(command string) time.Duration {
	switch {
	case command == deviceparse.ConcServicesCommand ||
		command == deviceparse.ConcServicesFieldsCommand ||
		strings.Contains(command, "/ip service"):
		return 1100 * time.Millisecond
	case command == pppoeparse.PDRadiusCommand ||
		strings.Contains(command, "/radius"):
		return 470 * time.Millisecond
	case strings.Contains(command, "/ip address"):
		return 160 * time.Millisecond
	default:
		return 0
	}
}

func (s *Server) commandDelay(command string) time.Duration {
	if s.config.CommandDelay != nil {
		return s.config.CommandDelay(command)
	}
	if s.profile.slowV6 {
		return defaultV6SlowDelay(command)
	}
	return 0
}
