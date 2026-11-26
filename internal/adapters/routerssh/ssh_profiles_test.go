package routerssh_test

import (
	"context"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
)

func allowSSHProfileRead() equipment.Code { return equipment.OK }

func waitFixtureConnectionsClosed(t *testing.T, server *sshfixture.Server) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if server.ActiveConnections() == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("fixture kept %d active connections open", server.ActiveConnections())
}

func TestSSHClientRealFleetProfiles(t *testing.T) {
	cases := []struct {
		name, profile        string
		wantKex, wantHostKey string
		wantCipher, wantMAC  string
	}{
		{
			name:        "curve25519_ssh_rsa",
			profile:     sshfixture.ProfileCurve25519RSA,
			wantKex:     ssh.KeyExchangeCurve25519,
			wantHostKey: ssh.KeyAlgoRSA,
		},
		{
			name:        "dh_gex_sha256_rsa_sha2_256",
			profile:     sshfixture.ProfileDHGEXSHA256RSASHA256,
			wantKex:     ssh.KeyExchangeDHGEXSHA256,
			wantHostKey: ssh.KeyAlgoRSASHA256,
		},
		{
			name:        "dh14_sha1_ssh_rsa",
			profile:     sshfixture.ProfileDH14SHA1RSA,
			wantKex:     ssh.InsecureKeyExchangeDH14SHA1,
			wantHostKey: ssh.KeyAlgoRSA,
			wantCipher:  ssh.InsecureCipherAES128CBC,
			wantMAC:     ssh.HMACSHA1,
		},
		{
			name:        "curve25519_libssh_ssh_rsa",
			profile:     sshfixture.ProfileCurve25519LibSSHRSA,
			wantKex:     "curve25519-sha256@libssh.org",
			wantHostKey: ssh.KeyAlgoRSA,
		},
		{
			name:        "curve25519_rsa_sha2_256",
			profile:     sshfixture.ProfileCurve25519RSASHA256,
			wantKex:     ssh.KeyExchangeCurve25519,
			wantHostKey: ssh.KeyAlgoRSASHA256,
		},
		{
			name:        "dh1_sha1_ssh_rsa",
			profile:     sshfixture.ProfileDH1SHA1RSA,
			wantKex:     ssh.InsecureKeyExchangeDH1SHA1,
			wantHostKey: ssh.KeyAlgoRSA,
			wantCipher:  ssh.InsecureCipherAES128CBC,
			wantMAC:     ssh.HMACSHA1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server, err := sshfixture.Start(sshfixture.Config{Profile: tc.profile})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()

			device := equipment.Device{Address: "127.0.0.1", Port: server.Port()}
			adapter := routerssh.Adapter{}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			fp, code := adapter.Inspect(ctx, device)
			if code != equipment.OK || fp != server.Fingerprint() || server.Auth.Load() != 0 {
				t.Fatalf("inspect failed: code=%s fp=%q want=%q auth=%d", code, fp, server.Fingerprint(), server.Auth.Load())
			}
			device.Fingerprint = fp

			obs, code := adapter.Query(ctx, device, "reader", sshfixture.Password, allowSSHProfileRead)
			if code != equipment.OK || obs == nil || obs.CPU != 12 || server.Commands.Load() == 0 {
				t.Fatalf("query failed: code=%s obs=%+v commands=%d", code, obs, server.Commands.Load())
			}
			assertNegotiatedAlgorithms(t, server.Negotiated(), tc.wantKex, tc.wantHostKey, tc.wantCipher, tc.wantMAC)
			waitFixtureConnectionsClosed(t, server)
		})
	}
}

func assertNegotiatedAlgorithms(t *testing.T, got ssh.NegotiatedAlgorithms, wantKex, wantHostKey, wantCipher, wantMAC string) {
	t.Helper()
	if got.KeyExchange != wantKex || got.HostKey != wantHostKey {
		t.Fatalf("negotiated kex=%s hostkey=%s; want kex=%s hostkey=%s", got.KeyExchange, got.HostKey, wantKex, wantHostKey)
	}
	if wantCipher != "" && (got.Read.Cipher != wantCipher || got.Write.Cipher != wantCipher) {
		t.Fatalf("negotiated ciphers=%s/%s; want %s", got.Read.Cipher, got.Write.Cipher, wantCipher)
	}
	if wantMAC != "" && (got.Read.MAC != wantMAC || got.Write.MAC != wantMAC) {
		t.Fatalf("negotiated macs=%s/%s; want %s", got.Read.MAC, got.Write.MAC, wantMAC)
	}
}

func TestSSHClientKeyboardInteractiveProfile(t *testing.T) {
	t.Parallel()
	server, err := sshfixture.Start(sshfixture.Config{Profile: sshfixture.ProfileKeyboardInteractive})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	device := equipment.Device{Address: "127.0.0.1", Port: server.Port()}
	adapter := routerssh.Adapter{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	fp, code := adapter.Inspect(ctx, device)
	if code != equipment.OK || fp != server.Fingerprint() || server.Auth.Load() != 0 {
		t.Fatalf("inspect failed: code=%s auth=%d", code, server.Auth.Load())
	}
	device.Fingerprint = fp

	obs, code := adapter.Query(ctx, device, "reader", sshfixture.Password, allowSSHProfileRead)
	if code != equipment.OK || obs == nil || server.Auth.Load() != 1 {
		t.Fatalf("keyboard-interactive read failed: code=%s obs=%+v auth=%d", code, obs, server.Auth.Load())
	}
	waitFixtureConnectionsClosed(t, server)

	_, code = adapter.Query(ctx, device, "reader", "wrong-fixture-secret", allowSSHProfileRead)
	if code != equipment.RadioCodeRemoteAuthFailed {
		t.Fatalf("rejected password returned %s, want %s", code, equipment.RadioCodeRemoteAuthFailed)
	}
	if server.Auth.Load() != 2 {
		t.Fatalf("rejected keyboard-interactive retried authentication: total auth attempts=%d, want 2", server.Auth.Load())
	}
	waitFixtureConnectionsClosed(t, server)
}

func TestSSHClientSlowV6ProfileAndTimeout(t *testing.T) {
	t.Run("within_budget", func(t *testing.T) {
		t.Parallel()
		server, err := sshfixture.Start(sshfixture.Config{Profile: sshfixture.ProfileV6Slow})
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()

		device := equipment.Device{Address: "127.0.0.1", Port: server.Port()}
		adapter := routerssh.Adapter{}
		ctx, cancel := context.WithTimeout(context.Background(), equipment.QueryBudget)
		defer cancel()

		fp, code := adapter.Inspect(ctx, device)
		if code != equipment.OK || fp != server.Fingerprint() {
			t.Fatalf("inspect failed: code=%s", code)
		}
		device.Fingerprint = fp

		started := time.Now()
		diag, code := adapter.CollectPPDiagnostic(ctx, equipment.PDDiagnosticRequest{
			Device: device,
			User:   "reader",
			Secret: sshfixture.Password,
			Scope:  equipment.PDRadius,
			Check:  allowSSHProfileRead,
		})
		elapsed := time.Since(started)
		if code != equipment.OK || diag == nil {
			t.Fatalf("slow v6 RADIUS read failed: code=%s diag=%+v", code, diag)
		}
		if elapsed < 400*time.Millisecond {
			t.Fatalf("slow v6 RADIUS read returned too fast (%s); delay not applied", elapsed)
		}
		waitFixtureConnectionsClosed(t, server)
	})

	t.Run("exceeds_budget", func(t *testing.T) {
		t.Parallel()
		server, err := sshfixture.Start(sshfixture.Config{
			Profile: sshfixture.ProfileV6Slow,
			CommandDelay: func(string) time.Duration {
				return 500 * time.Millisecond
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()

		device := equipment.Device{Address: "127.0.0.1", Port: server.Port(), Fingerprint: server.Fingerprint()}
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
		defer cancel()

		_, code := (routerssh.Adapter{}).Query(ctx, device, "reader", sshfixture.Password, allowSSHProfileRead)
		if code != equipment.RadioCodeDeadlineExceeded {
			t.Fatalf("slow v6 overflow returned %s, want %s", code, equipment.RadioCodeDeadlineExceeded)
		}
		waitFixtureConnectionsClosed(t, server)
	})
}
