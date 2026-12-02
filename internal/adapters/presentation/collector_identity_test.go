package presentation

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/collectorssh"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
)

func TestCollectorIdentityMatchesInvitationAndKeepsPriorPin(t *testing.T) {
	// ignored: the identity check only needs a synthetic public key.
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	identity := collectorServerIdentity(key, false)
	site := ipc.DesktopCollector{Host: "collector.example", Port: 22, Fingerprint: identity.Fingerprint, User: "fixture"}
	desktop := collectorDesktop{config: collectorConfiguration{Servers: map[string]ipc.DesktopCollector{"fixture": site}}}
	raw := access.FormatInviteTicket(access.InviteTicket{Company: "Fixture", Host: site.Host, Port: site.Port,
		HostKey: site.Fingerprint, User: site.User, Code: "ABCD-EFGH", Expires: time.Now().Add(time.Hour)})
	preview := (&App{}).CollectorPreviewInvite(raw)
	if preview.Code != "OK" || preview.VerificationCode == "" || preview.VerificationCode != identity.VerificationCode {
		t.Fatal("invitation and server confirmation use different identities")
	}
	if identity.ConsoleCommand != "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub" {
		t.Fatal("administrator has no matching console command")
	}
	server := collectorssh.Server{Host: "COLLECTOR.example", Port: 22}
	if desktop.acceptsHostFingerprint(server, "SHA256:changed") {
		t.Fatal("an existing pin could be replaced through another account")
	}
}
