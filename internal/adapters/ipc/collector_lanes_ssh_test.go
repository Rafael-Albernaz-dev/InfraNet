package ipc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestCollectorConcurrentCachedReadsPreserveRouterCommandCount(t *testing.T) {
	j := newPPJourney(t)
	observation := j.collect(uuid.NewString())
	remote := collectorClientForPPJourney(t, j)
	profile, activation := remote.profile, remote.activation
	beforeAuth, beforeCommands := j.peer.Auth.Load(), j.peer.Commands.Load()
	replies := make(chan Response, 12)
	for range cap(replies) {
		go func() {
			replies <- remote.Call(t.Context(), Request{
				Op: "pppoe.current", ExpectedProfile: profile, ExpectedActivation: activation,
				PPPoE: &equipment.PPInput{DeviceID: j.device},
			})
		}()
	}
	for range cap(replies) {
		r := <-replies
		if r.Code != foundation.OK || r.Data == nil || r.Data.PPPoE == nil || r.Data.PPPoE.Current == nil {
			t.Fatalf("collector lost the sampled observation: %s", r.Code)
		}
		if r.Data.PPPoE.Current.ID != observation.ID {
			t.Fatal("cached reply changed observation")
		}
	}
	auths, commands := j.peer.Auth.Load(), j.peer.Commands.Load()
	t.Logf("12 concurrent collector reads: router authentications %d → %d, commands %d → %d",
		beforeAuth, auths, beforeCommands, commands)
	if auths != beforeAuth || commands != beforeCommands {
		t.Fatal("desktop relay lanes added router work")
	}
}

func TestCollectorRelayStaysAdmittedBeyondTheIdleDeadline(t *testing.T) {
	j := newPPJourney(t)
	collectorClientForPPJourney(t, j)
	const pathSuffix = "runtime/" + relaySocket
	process, err := connectRelayFixture(filepath.Join(j.root, pathSuffix), strings.Repeat("a", 64))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(process.cancel)
	if err := process.awaitAdmission(t.Context()); err != nil {
		t.Fatal(err)
	}
	go process.keepRelayAlive(relayIdle / 3)
	timer := time.NewTimer(relayIdle + time.Second)
	defer timer.Stop()
	select {
	case <-process.done:
		t.Fatal("the original relay closed while the desktop was idle")
	case <-timer.C:
	}
	if err := process.awaitAdmission(t.Context()); err != nil {
		t.Fatalf("the idle relay could not deliver a new request: %v", err)
	}
}

func TestCollectorEnlaceFollowsSessionAfterObservationChanges(t *testing.T) {
	j, observation, row, _ := radioIndexIPCSource(t)
	remote := collectorClientForPPJourney(t, j)
	newer := j.collect(uuid.NewString())
	if observation.ID == newer.ID {
		t.Fatal("the fixture did not replace the observation")
	}
	r := remote.Call(t.Context(), Request{Op: "radio.enlace", ExpectedProfile: remote.profile, ExpectedActivation: remote.activation,
		Radio: &equipment.RadioInput{DeviceID: j.device, ObservationID: observation.ID, RowID: row.ID,
			Session: &equipment.SessionIdentity{Login: row.Login, Caller: row.Caller}}})
	if r.Code != foundation.OK || r.Data == nil || r.Data.Radio == nil || r.Data.Radio.Enlace == nil {
		t.Fatalf("Enlace did not follow the active session: %s", r.Code)
	}
}

func collectorClientForPPJourney(t *testing.T, j *ppJourney) *AccountClient {
	t.Helper()
	ctx := t.Context()
	state := filepath.Join(j.root, "state")
	// ignored: this journey only connects one of the registered machines.
	id, _ := registerRelayTestMachines(t, ctx, j.store, security.Crypto{})
	j.server.AttachCollectorTransfer(state, j.store, vault.New(nil))
	if err := j.server.EnableCollectorRelay(state); err != nil {
		t.Fatal(err)
	}
	client := newRelayFixtureAccount(t, filepath.Join(j.root, "runtime"), id)
	r := client.Call(ctx, Request{Op: "access.login", Name: "synthetic", Password: "synthetic PPPoE password"})
	if r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	r = client.Call(ctx, Request{Op: "company.select", Name: j.client.profile})
	if r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	return client
}

func newRelayFixtureAccount(t *testing.T, runtime, machine string) *AccountClient {
	t.Helper()
	dir := filepath.Join(filepath.Dir(runtime), "peer-"+machine[:1])
	client := NewAccountClient("", dir, uint32(os.Getuid()))
	path := filepath.Join(runtime, relaySocket)
	client.transport.relay = newCollectorClient(CollectorEndpoint{}, func(context.Context) (*relayProcess, error) {
		return connectRelayFixture(path, machine)
	})
	t.Cleanup(client.CloseCollectorRelay)
	return client
}

func connectRelayFixture(path, id string) (*relayProcess, error) {
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := writeFrameLimit(conn, relayHello{Machine: id}, 128); err != nil {
		conn.Close()
		return nil, err
	}
	return newRelayProcess(func() { conn.Close() }, conn, conn, func() error { return nil }), nil
}
