package routerssh_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

// Aceite L-SSH-COMPAT (Claude, 20/11). Não editar.
// Equipamento antigo (CPE, rádio, roteador) tem de conectar como no WinBox/PuTTY:
// chave RSA pequena, login só por keyboard-interactive e algoritmos antigos.
// O app prefere sempre o moderno; o antigo fica no fim da lista.

const aceiteCompatSenha = "segredo-sintetico"

func aceiteCompatServer(t *testing.T, cfg *ssh.ServerConfig, signer ssh.Signer) equipment.Device {
	t.Helper()
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go aceiteCompatServe(conn, cfg)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	return equipment.Device{Address: "127.0.0.1", Port: port, Fingerprint: ssh.FingerprintSHA256(signer.PublicKey())}
}

func aceiteCompatServe(conn net.Conn, cfg *ssh.ServerConfig) {
	defer conn.Close()
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for ch := range chans {
		_ = ch.Reject(ssh.Prohibited, "aceite")
	}
}

func aceiteCompatPassword() *ssh.ServerConfig {
	return &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		if string(pw) == aceiteCompatSenha {
			return &ssh.Permissions{}, nil
		}
		return nil, ssh.ErrNoAuth
	}}
}

func aceiteCompatEd25519(t *testing.T) ssh.Signer {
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

func aceiteCompatOpen(t *testing.T, d equipment.Device, secret string) pulse.ReadFault {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, fault := routerssh.OpenLive(ctx, d, "leitura", secret)
	if session != nil {
		session.Close()
	}
	return fault
}

// A .174 oferece RSA de 768 bits: hoje o Go recusa antes do login.
func TestAceiteCompatChaveRSA768(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 768)
	if err != nil {
		t.Fatalf("o binário precisa aceitar RSA abaixo de 1024 bits (chave de equipamento antigo): %v", err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	d := aceiteCompatServer(t, aceiteCompatPassword(), signer)
	want := d.Fingerprint
	d.Fingerprint = ""
	got, code := routerssh.Adapter{}.Inspect(context.Background(), d)
	if code != equipment.OK || got != want {
		t.Fatalf("primeira conexão com RSA 768: code=%s fingerprint=%q", code, got)
	}
	d.Fingerprint = want
	if fault := aceiteCompatOpen(t, d, aceiteCompatSenha); fault != pulse.ReadOK {
		t.Fatalf("login com RSA 768: %s", fault)
	}
}

// Equipamento que só aceita keyboard-interactive: senha certa entra, errada é recusada.
func TestAceiteCompatSoKeyboardInteractive(t *testing.T) {
	cfg := &ssh.ServerConfig{KeyboardInteractiveCallback: func(
		_ ssh.ConnMetadata, ask ssh.KeyboardInteractiveChallenge,
	) (*ssh.Permissions, error) {
		answers, err := ask("", "", []string{"Password: "}, []bool{false})
		if err == nil && len(answers) == 1 && answers[0] == aceiteCompatSenha {
			return &ssh.Permissions{}, nil
		}
		return nil, ssh.ErrNoAuth
	}}
	d := aceiteCompatServer(t, cfg, aceiteCompatEd25519(t))
	if fault := aceiteCompatOpen(t, d, aceiteCompatSenha); fault != pulse.ReadOK {
		t.Fatalf("keyboard-interactive com a senha certa: %s", fault)
	}
	if fault := aceiteCompatOpen(t, d, "senha-errada"); fault != pulse.ReadRefused {
		t.Fatalf("keyboard-interactive com a senha errada deve ser recusa: %s", fault)
	}
}

// Equipamento que só fala group1-sha1, aes128-cbc e hmac-sha1.
func TestAceiteCompatAlgoritmosAntigos(t *testing.T) {
	cfg := aceiteCompatPassword()
	cfg.KeyExchanges = []string{ssh.InsecureKeyExchangeDH1SHA1}
	cfg.Ciphers = []string{ssh.InsecureCipherAES128CBC}
	cfg.MACs = []string{ssh.HMACSHA1}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	d := aceiteCompatServer(t, cfg, signer)
	if fault := aceiteCompatOpen(t, d, aceiteCompatSenha); fault != pulse.ReadOK {
		t.Fatalf("equipamento só com algoritmos antigos: %s", fault)
	}
}
