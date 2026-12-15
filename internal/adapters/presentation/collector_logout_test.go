package presentation

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
)

func TestCollectorLogoutRetriesAfterReconnect(t *testing.T) {
	local, remote := newOperationalRig(t), newOperationalRig(t)
	const password = "synthetic logout test password"
	if result := remote.app.Register("fixture", password); result.Code != "OK" {
		t.Fatal(result.Code)
	}
	const id = "0102030405060708"
	dir := filepath.Join(local.root, "client")
	client, site, online := fixtureCollectorClient(t, remote, dir, id)
	login := client.Call(remote.ctx, ipc.Request{Op: "access.login", Name: "fixture", Password: password, Remember: true})
	client.CloseCollectorRelay()
	if login.Code != foundation.OK {
		t.Fatal(login.Code)
	}
	if err := saveCollectorConfiguration(dir, collectorConfiguration{Servers: map[string]ipc.DesktopCollector{id: site}}); err != nil {
		t.Fatal(err)
	}
	assertQueuedCollectorLogout(t, local, remote, dir, id, online)
}

func fixtureCollectorClient(t *testing.T, remote *operationalRig, dir, id string) (*ipc.AccountClient, ipc.DesktopCollector, *atomic.Bool) {
	t.Helper()
	machineKey, public, err := collectorMachineKey(filepath.Join(dir, id))
	if err != nil {
		t.Fatal(err)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(public))
	if err != nil {
		t.Fatal(err)
	}
	machine := access.Machine{ID: strings.Repeat("a", 64), Name: "Fixture PC", Key: public}
	if code := remote.st.Update(remote.ctx, func(st *access.State) access.Code {
		st.Machines = []access.Machine{machine}
		return access.OK
	}); code != access.OK {
		t.Fatal(code)
	}
	remote.server.AttachCollectorTransfer(filepath.Join(remote.root, "state"), remote.st, remote.provider)
	if err := remote.server.EnableCollectorRelay(filepath.Join(remote.root, "state")); err != nil {
		t.Fatal(err)
	}
	site, hostKey, online := listenLogoutRelay(t, key, filepath.Join(remote.root, "runtime"), machine.ID)
	uid := uint32(os.Getuid())
	endpoint, grantDir, err := ipc.RegisteredCollectorTarget(dir, id, site)
	if err != nil {
		t.Fatal(err)
	}
	if machineKey != endpoint.IdentityFile {
		t.Fatal("fixture identity differs from desktop identity")
	}
	pin := fmt.Sprintf("[%s]:%d %s", site.Host, site.Port, ssh.MarshalAuthorizedKey(hostKey))
	if err := writeCollectorFile(grantDir, "known_hosts", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	client, err := ipc.NewCollectorAccountClient(endpoint, grantDir, uid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.CloseCollectorRelay)
	return client, site, online
}

func assertQueuedCollectorLogout(t *testing.T, local, remote *operationalRig, dir, id string, online *atomic.Bool) {
	t.Helper()
	assertGrants := func(want int) {
		t.Helper()
		state, code := remote.st.Read(remote.ctx)
		if code != access.OK || len(state.Grants) != want {
			t.Fatalf("remote grant count=%d, expected %d, code=%s", len(state.Grants), want, code)
		}
	}
	assertGrants(1)
	uid := uint32(os.Getuid())
	openDesktop := func() *App {
		return NewCollectorDesktop(ipc.NewAccountClient(filepath.Join(local.root, "runtime"), dir, uid), dir, uid)
	}
	online.Store(false)
	if result := openDesktop().Logout(); result.Code != "OK" || result.PendingCollectorLogouts != 1 {
		t.Fatalf("offline logout: %s, pending=%d", result.Code, result.PendingCollectorLogouts)
	}
	config, err := ipc.ReadCollectorConfiguration(dir, uid)
	if err != nil || len(config.LogoutPending) != 1 || config.LogoutPending[0] != id {
		t.Fatalf("offline logout was not saved for retry: %v", err)
	}
	assertGrants(1)
	online.Store(true)
	if result := openDesktop().Status(); result.Code != "OK" || result.PendingCollectorLogouts != 0 || result.Authenticated {
		t.Fatalf("status after reconnect: %s, pending=%d, authenticated=%t",
			result.Code, result.PendingCollectorLogouts, result.Authenticated)
	}
	config, err = ipc.ReadCollectorConfiguration(dir, uid)
	if err != nil || len(config.LogoutPending) != 0 {
		t.Fatalf("completed logout remained pending: %v", err)
	}
	assertGrants(0)
}

func listenLogoutRelay(
	t *testing.T, machineKey ssh.PublicKey, runtime, machine string,
) (ipc.DesktopCollector, ssh.PublicKey, *atomic.Bool) {
	t.Helper()
	online := new(atomic.Bool)
	online.Store(true)
	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, offered ssh.PublicKey) (*ssh.Permissions, error) {
		if string(offered.Marshal()) != string(machineKey.Marshal()) {
			return nil, fmt.Errorf("fixture machine key rejected")
		}
		return nil, nil
	}}
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	host, err := ssh.NewSignerFromKey(private)
	if err != nil {
		t.Fatal(err)
	}
	config.AddHostKey(host)
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			if !online.Load() {
				conn.Close()
				continue
			}
			go serveLogoutRelay(conn, config, runtime, machine)
		}
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	site := ipc.DesktopCollector{Host: "127.0.0.1", Port: uint16(port), Fingerprint: ssh.FingerprintSHA256(host.PublicKey())}
	return site, host.PublicKey(), online
}

func serveLogoutRelay(conn net.Conn, config *ssh.ServerConfig, runtime, machine string) {
	defer conn.Close()
	server, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer server.Close()
	go ssh.DiscardRequests(requests)
	for incoming := range channels {
		if incoming.ChannelType() != "session" {
			incoming.Reject(ssh.UnknownChannelType, "fixture accepts only sessions")
			continue
		}
		channel, commands, err := incoming.Accept()
		if err != nil {
			return
		}
		go func() {
			defer channel.Close()
			for cmd := range commands {
				cmd.Reply(cmd.Type == "exec", nil)
				if cmd.Type == "exec" {
					bridgeLogoutRelay(channel, runtime, machine)
					return
				}
			}
		}()
	}
}

func bridgeLogoutRelay(channel ssh.Channel, runtime, machine string) {
	in, writer, err := os.Pipe()
	if err != nil {
		return
	}
	defer in.Close()
	out, relay, err := os.Pipe()
	if err != nil {
		writer.Close()
		return
	}
	defer out.Close()
	go func() {
		defer writer.Close()
		// ignored: the fixture only relays bytes within the test process.
		_, _ = io.Copy(writer, channel)
	}()
	go func() {
		defer relay.Close()
		// ignored: a closed session ends the fixture relay.
		_ = ipc.RunCollectorRelay(runtime, machine, false, false, in, relay)
	}()
	// ignored: response byte counts are immaterial to the fixture.
	_, _ = io.Copy(channel, out)
}
