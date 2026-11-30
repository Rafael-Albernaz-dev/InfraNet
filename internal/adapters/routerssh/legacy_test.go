package routerssh

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"log"
	"net"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/testwait"
)

func TestSSHNegotiatesModernAlgorithmsBeforeFallback(t *testing.T) {
	modernSigner := testEd25519Signer(t)
	legacySigner := testRSASigner(t, 2048)
	for _, tc := range []struct {
		name, kex, hostKey, cipher string
		signer                     ssh.Signer
	}{
		{"legacy-only", ssh.InsecureKeyExchangeDH14SHA1, ssh.KeyAlgoRSA, ssh.InsecureCipherAES128CBC, legacySigner},
		{"modern-available", ssh.KeyExchangeCurve25519, ssh.KeyAlgoED25519, ssh.CipherAES128GCM, modernSigner},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &ssh.ServerConfig{NoClientAuth: true}
			server.AddHostKey(legacySigner)
			server.KeyExchanges = []string{ssh.InsecureKeyExchangeDH14SHA1}
			server.Ciphers = []string{ssh.InsecureCipherAES128CBC}
			if tc.signer == modernSigner {
				server.AddHostKey(modernSigner)
				server.KeyExchanges = append(server.KeyExchanges, ssh.KeyExchangeCurve25519)
				server.Ciphers = append(server.Ciphers, ssh.CipherAES128GCM)
			}
			d, conn := dialHandshakePeer(t, server, tc.signer)
			d.ID = "synthetic-device"
			var journal bytes.Buffer
			var journalMu sync.Mutex
			prevOut := log.Writer()
			log.SetOutput(&syncTestLogWriter{mu: &journalMu, buf: &journal})
			t.Cleanup(func() { log.SetOutput(prevOut) })
			result, code := connectSSH(context.Background(), conn, connDialSpec{device: d, user: "synthetic"}, false)
			if code != equipment.OK {
				t.Fatal(code)
			}
			defer result.Close()
			meta, ok := result.Conn.(ssh.AlgorithmsConnMetadata)
			if !ok {
				t.Fatal("expected negotiation details")
			}
			a := meta.Algorithms()
			if a.KeyExchange != tc.kex || a.HostKey != tc.hostKey || a.Read.Cipher != tc.cipher || a.Write.Cipher != tc.cipher {
				t.Fatalf("negotiated %+v; wanted %s, %s, %s", a, tc.kex, tc.hostKey, tc.cipher)
			}
			if tc.signer == modernSigner && len(result.legacy) != 0 {
				t.Fatalf("modern connection reported old algorithms: %v", result.legacy)
			}
			want := "routerssh conn event=negotiated device=" + d.ID + " kex=" + tc.kex + " hostkey=" + tc.hostKey
			journalMu.Lock()
			recorded := strings.Contains(journal.String(), want)
			journalMu.Unlock()
			if !recorded {
				t.Fatalf("journal is missing the negotiated algorithms: %s", want)
			}
		})
	}
}

func TestFallbackAlgorithmsFollowModern(t *testing.T) {
	modern, fallback := ssh.SupportedAlgorithms(), ssh.InsecureAlgorithms()
	c := config("synthetic")
	if !reflect.DeepEqual(c.KeyExchanges, append(modern.KeyExchanges, fallback.KeyExchanges...)) ||
		!reflect.DeepEqual(c.HostKeyAlgorithms, append(modern.HostKeys, fallback.HostKeys...)) ||
		!reflect.DeepEqual(c.Ciphers, append(modern.Ciphers, fallback.Ciphers...)) ||
		!reflect.DeepEqual(c.MACs, append(modern.MACs, fallback.MACs...)) {
		t.Fatal("client must retain modern order and append every fallback algorithm")
	}
}

func TestSSHRekeyRechecksPinAndKeepsInitialLegacyReport(t *testing.T) {
	signer := testRSASigner(t, 768)
	server := &ssh.ServerConfig{NoClientAuth: true}
	server.KeyExchanges = []string{ssh.InsecureKeyExchangeDH1SHA1}
	server.Ciphers = []string{ssh.InsecureCipherAES128CBC}
	server.MACs = []string{ssh.InsecureHMACSHA196}
	server.RekeyThreshold = 1024
	server.AddHostKey(signer)
	d, conn := dialHandshakePeer(t, server, signer)
	var checks atomic.Int32
	check := func() equipment.Code {
		checks.Add(1)
		return equipment.OK
	}
	result, code := connectSSH(context.Background(), conn, connDialSpec{device: d, user: "synthetic", check: check}, false)
	if code != equipment.OK {
		t.Fatal(code)
	}
	defer result.Close()
	data := bytes.Repeat([]byte("a"), 2000)
	limit := testwait.Limit(t)
	for i := 0; i < 20 && checks.Load() < 2 && time.Now().Before(limit); i++ {
		accepted, echoed, err := result.SendRequest("test-rekey", true, data)
		if err != nil || !accepted || !bytes.Equal(echoed, data) {
			t.Fatalf("peer stopped responding during rekey: accepted=%v err=%v", accepted, err)
		}
	}
	want := []string{"rsa-768", ssh.InsecureKeyExchangeDH1SHA1, ssh.KeyAlgoRSA, ssh.InsecureCipherAES128CBC, ssh.InsecureHMACSHA196}
	if checks.Load() < 2 || result.fingerprint != d.Fingerprint || !reflect.DeepEqual(result.legacy, want) {
		t.Fatalf("checks=%d, same pin=%v, legacy=%v, want=%v", checks.Load(), result.fingerprint == d.Fingerprint, result.legacy, want)
	}
}

func TestSSHReportsUnsupportedAuthWithoutCallingPassword(t *testing.T) {
	signer := testEd25519Signer(t)
	server := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
		return nil, errors.New("unknown key")
	}}
	server.AddHostKey(signer)
	d, conn := dialHandshakePeer(t, server, signer)
	_, code := connectSSH(context.Background(), conn, connDialSpec{device: d, user: "synthetic", secret: "local"}, false)
	if code != equipment.RadioCodeSSHAuthMethodUnsupported {
		t.Fatalf("public-key-only peer: %s", code)
	}
}

func TestSSHBlocksAnUntrustedHostBeforeAuthentication(t *testing.T) {
	signer := testEd25519Signer(t)
	for _, tc := range []struct {
		name, fingerprint string
		code              equipment.Code
	}{
		{"without pin", "", equipment.TrustRequired},
		{"different pin", ssh.FingerprintSHA256(testEd25519Signer(t).PublicKey()), equipment.TrustChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var authCalls atomic.Int32
			server := &ssh.ServerConfig{PasswordCallback: func(ssh.ConnMetadata, []byte) (*ssh.Permissions, error) {
				authCalls.Add(1)
				return nil, ssh.ErrNoAuth
			}}
			server.AddHostKey(signer)
			d, conn := dialHandshakePeer(t, server, signer)
			d.Fingerprint = tc.fingerprint
			_, code := connectSSH(context.Background(), conn, connDialSpec{device: d, user: "synthetic", secret: "local"}, false)
			if code != tc.code || authCalls.Load() != 0 {
				t.Fatalf("code=%s auth calls=%d", code, authCalls.Load())
			}
		})
	}
}

func testRSASigner(t *testing.T, bits int) ssh.Signer {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	algorithmSigner, ok := signer.(ssh.AlgorithmSigner)
	if !ok {
		t.Fatal("RSA signer should offer algorithm selection")
	}
	signer, err = ssh.NewSignerWithAlgorithms(algorithmSigner, []string{ssh.KeyAlgoRSA})
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func testEd25519Signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func dialHandshakePeer(t *testing.T, server *ssh.ServerConfig, signer ssh.Signer) (equipment.Device, net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go serveHandshakePeer(listener, server)
	conn, err := net.DialTimeout("tcp", listener.Addr().String(), time.Until(testwait.Limit(t)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(testwait.Limit(t)); err != nil {
		t.Fatal(err)
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("loopback fixture should bind TCP")
	}
	return equipment.Device{Address: "127.0.0.1", Port: address.Port, Fingerprint: ssh.FingerprintSHA256(signer.PublicKey())}, conn
}

func serveHandshakePeer(listener net.Listener, server *ssh.ServerConfig) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}
	defer conn.Close()
	peer, _, requests, err := ssh.NewServerConn(conn, server)
	if err != nil {
		return
	}
	defer peer.Close()
	for request := range requests {
		if err := request.Reply(true, request.Payload); err != nil {
			return
		}
	}
}
