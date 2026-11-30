package collectorssh

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestServerUsesPinnedHostKeyWhenSeveralAreOffered(t *testing.T) {
	addr, keys := serveHostKeyFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	first, err := addr.HostKey(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pinned := keys[0]
	if first.Type() == pinned.Type() {
		pinned = keys[1]
	}
	pinFile := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(pinFile, []byte(knownhosts.Line([]string{addr.Address()}, pinned)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	verify, err := knownhosts.New(pinFile)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := ssh.FingerprintSHA256(pinned)
	key, err := addr.KnownHostKey(ctx, verify)
	if err != nil || ssh.FingerprintSHA256(key) != fingerprint {
		t.Fatalf("legacy pin: %v", err)
	}
	key, err = addr.HostKeyByFingerprint(ctx, fingerprint)
	if err != nil || ssh.FingerprintSHA256(key) != fingerprint {
		t.Fatalf("ticket fingerprint: %v", err)
	}
	if _, err := addr.HostKeyByFingerprint(ctx, "SHA256:different"); !errors.Is(err, ErrHostKeyChanged) {
		t.Fatalf("changed identity: %v", err)
	}
}

func serveHostKeyFixture(t *testing.T) (Server, []ssh.PublicKey) {
	t.Helper()
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	var keys []ssh.PublicKey
	for _, private := range []any{ed, ec} {
		signer, err := ssh.NewSignerFromKey(private)
		if err != nil {
			t.Fatal(err)
		}
		cfg.AddHostKey(signer)
		keys = append(keys, signer.PublicKey())
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(5 * time.Second))
			server, _, _, err := ssh.NewServerConn(conn, cfg)
			if err == nil {
				server.Close()
			}
			conn.Close()
		}
	}()
	t.Cleanup(func() { l.Close(); <-done })
	return Server{Host: "127.0.0.1", Port: uint16(l.Addr().(*net.TCPAddr).Port)}, keys
}
