package routerssh_test

import (
	"context"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeLogTargetStore struct {
	mu     sync.Mutex
	target equipment.PPTarget
	saved  []equipment.DeviceLog
}

func (f *fakeLogTargetStore) ReadPPTarget(_ context.Context, company, id string, _ bool) (equipment.PPTarget, equipment.Code) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.target.Device.ID != id || f.target.Company != company {
		return equipment.PPTarget{}, equipment.Invalid
	}
	return f.target, equipment.OK
}

func (f *fakeLogTargetStore) SaveDeviceLog(
	_ context.Context, _ string, _ equipment.PPTarget, dlog equipment.DeviceLog,
) equipment.Code {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.saved = append(f.saved, dlog)
	return equipment.OK
}

type fakeLogVault struct{ secret string }

func (fakeLogVault) Available() bool                   { return true }
func (fakeLogVault) Ready(string, string, []byte) bool { return true }
func (fakeLogVault) Seal(string, string, string, uint64, string, []byte) ([]byte, []byte, equipment.Code) {
	return nil, nil, equipment.OK
}
func (v fakeLogVault) Open(string, string, string, uint64, []byte, []byte) (string, equipment.Code) {
	return v.secret, equipment.OK
}
func (fakeLogVault) Stamp(string) (string, equipment.Code) { return "stamp", equipment.OK }

func cpeLogCommandFixture(cmds *[]string) func(string) (string, bool) {
	return func(cmd string) (string, bool) {
		if !strings.Contains(cmd, "/log find") {
			return "", false
		}
		*cmds = append(*cmds, cmd)
		switch len(*cmds) {
		case 1:
			return "C\t=2026-11-19\t=10:00:00\t=-10800\n" +
				"L\t*20\t=09:59:00\t=system,info\t=item added by tecnico\n" +
				"Z\t1\t*20\tfalse\n", true
		case 2:
			return "C\t=2026-11-19\t=10:02:00\t=-10800\nZ\t0\t*3\tfalse\n", true
		default:
			return "C\t=2026-11-19\t=10:02:00\t=-10800\n" +
				"L\t*3\t=10:01:30\t=interface,info\t=ether1 link up\n" +
				"Z\t1\t*3\tfalse\n", true
		}
	}
}

func TestCPEDeviceLogReaderCooldownAndCursorWrap(t *testing.T) {
	var cmds []string
	peer, err := sshfixture.Start(sshfixture.Config{Command: cpeLogCommandFixture(&cmds)})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()

	store := &fakeLogTargetStore{target: equipment.PPTarget{
		Installation: "inst", Company: "comp-1",
		Device: equipment.Device{
			ID: "cpe-1", Address: "127.0.0.1", Port: peer.Port(),
			Transport: equipment.TransportSSH, Active: true,
			Role: equipment.RoleCPE, Fingerprint: peer.Fingerprint(),
		},
		Credential: equipment.SealedCredential{Metadata: equipment.Credential{ID: "cred-1", User: "reader"}},
	}}
	reg := routerssh.NewRegistry()
	defer reg.Close()
	now := time.Date(2026, 11, 19, 13, 0, 0, 0, time.UTC)
	reader := routerssh.NewDeviceLogReader(store, fakeLogVault{secret: sshfixture.Password}, reg)
	reader.SetClock(func() time.Time { return now })

	if code := reader.ReadDeviceLog(context.Background(), "comp-1", "cpe-1"); code != equipment.OK {
		t.Fatalf("first read failed: %s", code)
	}
	if code := reader.ReadDeviceLog(context.Background(), "comp-1", "cpe-1"); code != equipment.OK {
		t.Fatalf("cooldown read failed: %s", code)
	}
	if len(cmds) != 1 || len(store.saved) != 1 {
		t.Fatalf("expected 1 SSH command under 60s cooldown, got cmds=%d saved=%d", len(cmds), len(store.saved))
	}
	now = now.Add(61 * time.Second)
	if code := reader.ReadDeviceLog(context.Background(), "comp-1", "cpe-1"); code != equipment.OK {
		t.Fatalf("post-cooldown wrap read failed: %s", code)
	}
	if len(cmds) != 3 || cmds[1] != deviceparse.DeviceLogCommand(0x20) || cmds[2] != deviceparse.DeviceLogCommand(0) {
		t.Fatalf("expected cursor 0x20 then wrap to 0, got %d commands", len(cmds))
	}
	if len(store.saved) != 2 || store.saved[1].MaxID != 3 || len(store.saved[1].Lines) != 1 {
		t.Fatalf("unexpected saved wrap log: %+v", store.saved)
	}
}

func TestCPEDeviceLogReaderUnreachableReturnsErrorQuickly(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	store := &fakeLogTargetStore{target: equipment.PPTarget{
		Installation: "inst", Company: "comp-1",
		Device: equipment.Device{
			ID: "cpe-off", Address: "127.0.0.1", Port: port,
			Transport: equipment.TransportSSH, Active: true,
			Role: equipment.RoleCPE, Fingerprint: "SHA256:fake",
		},
		Credential: equipment.SealedCredential{Metadata: equipment.Credential{ID: "cred-1", User: "reader"}},
	}}
	reg := routerssh.NewRegistry()
	defer reg.Close()
	reader := routerssh.NewDeviceLogReader(store, fakeLogVault{secret: "secret"}, reg)
	started := time.Now()
	code := reader.ReadDeviceLog(context.Background(), "comp-1", "cpe-off")
	if code == equipment.OK {
		t.Fatal("expected non-OK code for unreachable CPE")
	}
	if time.Since(started) > 5*time.Second {
		t.Fatalf("unreachable CPE blocked too long: %s", time.Since(started))
	}
	if len(store.saved) != 0 {
		t.Fatalf("unreachable CPE should not save log: %d", len(store.saved))
	}
}

type airOSLogTargetStore struct{ *fakeLogTargetStore }

func (airOSLogTargetStore) RadioCurrent(
	context.Context, string, string,
) (*equipment.RadioReading, *equipment.RadioProfile, equipment.Code) {
	return &equipment.RadioReading{Family: equipment.RadioAirOSV6, Compatible: true}, nil, equipment.OK
}

func TestCPELogReaderDistinguishesAnUnsupportedFamily(t *testing.T) {
	store := airOSLogTargetStore{&fakeLogTargetStore{target: equipment.PPTarget{
		Company: "company",
		Device: equipment.Device{ID: "test-unit", Active: true, Role: equipment.RoleCPE,
			Transport: equipment.TransportSSH, Fingerprint: "test"},
	}}}
	reader := routerssh.NewDeviceLogReader(store, fakeLogVault{}, nil)
	if code := reader.ReadDeviceLog(context.Background(), "company", "test-unit"); code != equipment.RadioCodeUnsupported {
		t.Fatalf("expected an explicit unsupported family before SSH, got %s", code)
	}
}
