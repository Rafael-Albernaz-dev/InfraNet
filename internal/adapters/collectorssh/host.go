// Package collectorssh handles SSH transport to a collector server.
package collectorssh

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type Server struct {
	Host string
	Port uint16
}

func (s Server) Address() string {
	port := s.Port
	if port == 0 {
		port = 22
	}
	return net.JoinHostPort(s.Host, strconv.FormatUint(uint64(port), 10))
}

func (s Server) Open(ctx context.Context, config *ssh.ClientConfig) (*ssh.Client, error) {
	address := s.Address()
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	client, channels, requests, err := ssh.NewClientConn(conn, address, config)
	if err != nil {
		return nil, errors.Join(err, conn.Close())
	}
	return ssh.NewClient(client, channels, requests), nil
}

var ErrHostKeyChanged = errors.New("collector server identity changed")

// HostKey reads the public identity before SSH user authentication.
func (s Server) HostKey(ctx context.Context) (ssh.PublicKey, error) {
	return s.readHostKey(ctx, nil, nil)
}

func (s Server) KnownHostKey(ctx context.Context, verify ssh.HostKeyCallback) (ssh.PublicKey, error) {
	key, err := s.readHostKey(ctx, verify, nil)
	var mismatch *knownhosts.KeyError
	if !errors.As(err, &mismatch) || len(mismatch.Want) == 0 {
		return key, err
	}
	var algorithms []string
	for _, pin := range mismatch.Want {
		algorithms = append(algorithms, hostAlgorithms(pin.Key)...)
	}
	return s.readHostKey(ctx, verify, algorithms)
}

func (s Server) HostKeyByFingerprint(ctx context.Context, fingerprint string) (ssh.PublicKey, error) {
	key, err := s.HostKey(ctx)
	if err != nil || ssh.FingerprintSHA256(key) == fingerprint {
		return key, err
	}
	offered := hostAlgorithms(key)
	for _, algorithms := range [][]string{
		{ssh.KeyAlgoED25519}, {ssh.KeyAlgoECDSA256}, {ssh.KeyAlgoECDSA384}, {ssh.KeyAlgoECDSA521},
		{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
	} {
		if slices.Contains(offered, algorithms[0]) {
			continue
		}
		candidate, err := s.readHostKey(ctx, nil, algorithms)
		if err == nil && ssh.FingerprintSHA256(candidate) == fingerprint {
			return candidate, nil
		}
	}
	return nil, ErrHostKeyChanged
}

func hostAlgorithms(key ssh.PublicKey) []string {
	if key.Type() == ssh.KeyAlgoRSA {
		return []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256}
	}
	return []string{key.Type()}
}

func (s Server) readHostKey(ctx context.Context, verify ssh.HostKeyCallback, algorithms []string) (ssh.PublicKey, error) {
	stopAfterIdentity := errors.New("server identity received")
	var found ssh.PublicKey
	capture := func(host string, address net.Addr, key ssh.PublicKey) error {
		if verify != nil {
			if err := verify(host, address, key); err != nil {
				return err
			}
		}
		found = key
		return stopAfterIdentity
	}
	client, err := s.Open(ctx, &ssh.ClientConfig{HostKeyAlgorithms: algorithms, HostKeyCallback: capture})
	if client != nil {
		return nil, errors.Join(stopAfterIdentity, client.Close())
	}
	if found == nil {
		return nil, err
	}
	return found, nil
}
