package ipc

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/cfgbackup"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/testsupport/sshfixture"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type inspectTestRemote struct {
	peer       *sshfixture.Server
	adapter    routerssh.Adapter
	identities map[string]string
	radioFail  bool
	configText string
	readPP     func(context.Context, equipment.PPReadRequest) (*equipment.PPReadResult, equipment.Code)
}

func (r *inspectTestRemote) Inspect(ctx context.Context, d equipment.Device) (string, equipment.Code) {
	d.Address = "127.0.0.1"
	return r.adapter.Inspect(ctx, d)
}

func (r *inspectTestRemote) Query(
	ctx context.Context, d equipment.Device, user, secret string, check func() equipment.Code,
) (*equipment.Observation, equipment.Code) {
	d.Address = "127.0.0.1"
	obs, code := r.adapter.Query(ctx, d, user, secret, check)
	if obs != nil && r.identities[d.ID] != "" {
		obs.Identity = r.identities[d.ID]
	}
	return obs, code
}

func (r *inspectTestRemote) CollectPPPoE(
	ctx context.Context, d equipment.Device, user, secret string, check func() equipment.Code,
) (*equipment.PPObservation, equipment.Code) {
	return r.adapter.CollectPPPoE(ctx, d, user, secret, check)
}

func (r *inspectTestRemote) ReadPP(ctx context.Context, req equipment.PPReadRequest) (*equipment.PPReadResult, equipment.Code) {
	if r.readPP != nil {
		return r.readPP(ctx, req)
	}
	return r.adapter.ReadPP(ctx, req)
}

func (r *inspectTestRemote) ReadRadio(
	ctx context.Context, d equipment.Device, user, secret string,
	family equipment.RadioFamily, check func() equipment.Code,
) (*equipment.RadioReading, equipment.Code) {
	if r.radioFail {
		return &equipment.RadioReading{
			DeviceID: d.ID,
			Failure:  &equipment.RadioFailure{Reason: "client-parse", Bytes: 128},
		}, equipment.Partial
	}
	return r.adapter.ReadRadio(ctx, d, user, secret, family, check)
}

func (r *inspectTestRemote) ReadConfig(
	_ context.Context, _ equipment.Device, _, _ string, check func() equipment.Code,
) (string, equipment.Code) {
	if check != nil {
		if c := check(); c != equipment.OK {
			return "", c
		}
	}
	return r.configText, equipment.OK
}

type noopConfigFiles struct{}

func (noopConfigFiles) WriteConfig(
	string, cfgbackup.Format, string, func(func() equipment.Code) equipment.Code,
) equipment.Code {
	return equipment.OK
}

type inspectFixture struct {
	server     *Server
	store      *storage.Store
	registry   *routerssh.Registry
	remote     *inspectTestRemote
	uiClient   *AccountClient
	inspector  *InspectClient
	companyID  string
	concID     string
	apID       string
	runtimeDir string
	sessionDir string
}

func newInspectFixtureWithSSH(t *testing.T, cfg sshfixture.Config) *inspectFixture {
	t.Helper()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{}
	for _, name := range []string{"runtime", "state", "client", "xdg"} {
		dirs[name] = filepath.Join(root, name)
		if err := os.Mkdir(dirs[name], 0700); err != nil {
			t.Fatal(err)
		}
	}
	store := openInspectStateFromTemplate(t, dirs["state"])
	uid := uint32(os.Getuid())
	account := access.New(store, testCrypto, time.Now, uid, "activation", store)
	peer, err := sshfixture.Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(peer.Close)
	registry := routerssh.NewRegistry()
	t.Cleanup(registry.Close)
	remote := &inspectTestRemote{
		peer:       peer,
		adapter:    routerssh.Adapter{Registry: registry},
		identities: map[string]string{},
		configText: "/system identity\nset name=Concentrador-Teste\n",
	}
	vlt := vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{7}, 32), nil })
	svc := equipment.New(account, store, vlt, remote, testEquipmentIDs{}, time.Now)
	cfgSvc := cfgbackup.New(account, store, vlt, remote, noopConfigFiles{}, testEquipmentIDs{})
	t.Cleanup(cfgSvc.Close)
	srv, err := ListenAccess(dirs["runtime"], uid, account, foundation.Status{Instance: "inspect-test"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	AttachEquipment(srv, svc)
	AttachEvents(srv, store)
	srv.AttachConfig(cfgSvc)
	attachInspectFixtureHooks(srv, store, registry, vlt)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	fx := &inspectFixture{
		server:     srv,
		store:      store,
		registry:   registry,
		remote:     remote,
		uiClient:   NewAccountClient(dirs["runtime"], dirs["client"], uid),
		inspector:  NewInspectClient(dirs["runtime"], dirs["xdg"], "", uid),
		runtimeDir: dirs["runtime"],
		sessionDir: dirs["xdg"],
	}
	fx.seedAccountAndDevices(t)
	return fx
}

func attachInspectFixtureHooks(srv *Server, store *storage.Store, registry *routerssh.Registry, v equipment.Vault) {
	AttachInspect(srv, InspectHooks{
		ProbeStore: store, ProbeVault: v, Registry: registry,
		RadioCurrent: store.RadioCurrent,
		Conns: func() []InspectConn {
			snaps := registry.Snapshots()
			out := make([]InspectConn, 0, len(snaps))
			for _, s := range snaps {
				var fs *InspectFirstSample
				if s.FirstSample != nil {
					fs = &InspectFirstSample{
						Scope: s.FirstSample.Scope, Source: s.FirstSample.Source,
						ElapsedMS: s.FirstSample.ElapsedMS, At: s.FirstSample.At,
					}
				}
				out = append(out, InspectConn{
					FirstSample: fs, DeviceID: s.DeviceID, OpenedAt: s.OpenedAt,
					ActiveChannels: s.ActiveChannels, Reopens: s.Reopens,
					ReopenReason: s.ReopenReason, LastError: string(s.LastError),
					LastErrorAt: s.LastErrorAt, Open: s.Open, Serialized: s.Serialized,
				})
			}
			return out
		},
		RecordFirstSample: registry.RecordFirstSample,
		AccountName: func(ctx context.Context) string {
			st, code := store.Read(ctx)
			if code == access.OK && st.Account != nil {
				return st.Account.Name
			}
			return ""
		},
		ActiveCompany: func(ctx context.Context) (string, string) {
			st, code := store.Read(ctx)
			if code != access.OK || st.Account == nil {
				return "", ""
			}
			for _, c := range st.Companies {
				if c.ID == st.Account.Profile {
					return c.ID, c.Name
				}
			}
			return st.Account.Profile, ""
		},
	})
}

func (f *inspectFixture) seedAccountAndDevices(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	loginResp := f.uiClient.Call(ctx, Request{
		Op: "access.login", Name: "tech", Password: "isolated-inspect-password",
	})
	if loginResp.Code != foundation.OK || loginResp.Data == nil || loginResp.Data.Profile == "" {
		t.Fatalf("login failed: %+v", loginResp)
	}
	f.companyID = loginResp.Data.Profile
	f.concID = f.enrollAndPinDevice(t, "Concentrador-Teste", "127.0.0.1", equipment.RoleConcentrator)
	f.apID = f.enrollAndPinDevice(t, "AP-Teste", "192.0.2.6", equipment.RoleAP)
}

func (f *inspectFixture) enrollAndPinDevice(t *testing.T, name, addr string, role equipment.Role) string {
	t.Helper()
	ctx := context.Background()
	id := uuid.NewString()
	f.remote.identities[id] = name
	req := func(op string, in *EquipmentInput) Request {
		return Request{
			Op: op, ExpectedProfile: f.uiClient.profile,
			ExpectedActivation: f.uiClient.activation, Equipment: in,
		}
	}
	r := f.uiClient.Call(ctx, req("inventory.enroll", &EquipmentInput{
		ID: id, Operation: uuid.NewString(), Name: name, Role: role,
		Address: addr, Port: f.remote.peer.Port(),
		Transport: equipment.TransportSSH, User: "reader", Secret: sshfixture.Password,
	}))
	if r.Code != foundation.OK {
		t.Fatalf("enroll %s: %s", name, r.Code)
	}
	insp := f.uiClient.Call(ctx, req("trust.inspect", &EquipmentInput{
		ID: id, Revision: 1, Operation: uuid.NewString(),
	}))
	if insp.Code != foundation.OK {
		t.Fatalf("inspect %s: %s", name, insp.Code)
	}
	call := func(q Request, want foundation.Code) Response {
		resp := f.uiClient.Call(ctx, q)
		if resp.Code != want {
			t.Fatalf("%s got %s want %s", q.Op, resp.Code, want)
		}
		return resp
	}
	pollEquipmentFixture(t, call, req, insp.Data.Equipment.Job.ID)
	qr := startFixtureDeviceQuery(ctx, f.uiClient, req, id)
	if qr.Code != foundation.OK {
		t.Fatalf("query %s: %s", name, qr.Code)
	}
	pollEquipmentFixture(t, call, req, qr.Data.Equipment.Job.ID)
	return id
}

func startFixtureDeviceQuery(
	ctx context.Context, client *AccountClient, req func(string, *EquipmentInput) Request, id string,
) Response {
	deadline := time.Now().Add(time.Second)
	for {
		qr := client.Call(ctx, req("device.query-start", &EquipmentInput{
			ID: id, Revision: 2, Operation: uuid.NewString(),
		}))
		if qr.Code != foundation.Busy || !time.Now().Before(deadline) {
			return qr
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestInspectorStatusAndAuthenticationLifecycle(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	st, code := fx.inspector.Status(ctx)
	if code != foundation.OK || st.Service != "ready" || st.CompanyID != fx.companyID || st.Authenticated {
		t.Fatalf("unexpected initial status: %+v (%s)", st, code)
	}
	if _, code := fx.inspector.Devices(ctx, "", "", false); code != foundation.Unauthenticated {
		t.Fatalf("expected UNAUTHENTICATED before login, got %s", code)
	}
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatalf("login failed: %s", code)
	}
	fx.verifySessionFileAndLogout(t, ctx)
}

func (f *inspectFixture) verifySessionFileAndLogout(t *testing.T, ctx context.Context) {
	t.Helper()
	sessFile := filepath.Join(f.sessionDir, "infranet-inspect.session")
	info, err := os.Stat(sessFile)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("session file must be 0600, got %v (err=%v)", info, err)
	}
	freshInspector := NewInspectClient(f.runtimeDir, f.sessionDir, "", uint32(os.Getuid()))
	devs, code := freshInspector.Devices(ctx, "", "", false)
	if code != foundation.OK || len(devs) != 2 {
		t.Fatalf("expected 2 devices across new CLI client, got %d (%s)", len(devs), code)
	}
	if code := freshInspector.Logout(ctx); code != foundation.OK {
		t.Fatalf("logout failed: %s", code)
	}
	if _, err := os.Stat(sessFile); !os.IsNotExist(err) {
		t.Fatalf("logout did not remove session file: %v", err)
	}
	if _, code := freshInspector.Devices(ctx, "", "", false); code != foundation.Unauthenticated {
		t.Fatalf("expected UNAUTHENTICATED after logout, got %s", code)
	}
	if code := freshInspector.Login(ctx, "wrong-password"); code != foundation.Unauthenticated {
		t.Fatalf("expected UNAUTHENTICATED for wrong password, got %s", code)
	}
}

func TestInspectorReadScopesConnsEventsAndPrivacy(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	if _, code := fx.inspector.Read(ctx, fx.concID, "write-something", false); code != foundation.Invalid {
		t.Fatalf("unknown/write scope must be rejected, got %s", code)
	}
	sessReport, code := fx.inspector.Read(ctx, "Concentrador-Teste", "sessions", false)
	if code != foundation.OK || sessReport.Code != string(foundation.OK) || sessReport.Counts["sessions"] == 0 {
		t.Fatalf("unexpected sessions read report: %+v (%s)", sessReport, code)
	}
	rawJSON, _ := json.Marshal(sessReport)
	if strings.Contains(string(rawJSON), sshfixture.Password) || strings.Contains(string(rawJSON), "AA:BB:CC") {
		t.Fatalf("privacy leak in default sessions report: %s", string(rawJSON))
	}
	fx.verifyRadioFailureAndConfigRead(t, ctx)
	fx.verifyConnsAndEvents(t, ctx)
}

func (f *inspectFixture) verifyRadioFailureAndConfigRead(t *testing.T, ctx context.Context) {
	t.Helper()
	f.remote.radioFail = true
	radioReport, code := f.inspector.Read(ctx, "192.0.2.6", "radio", false)
	if code != foundation.OK || radioReport.Code != string(equipment.Partial) || radioReport.Reason != "client-parse" {
		t.Fatalf("expected radio client-parse failure reason, got %+v (%s)", radioReport, code)
	}
	devs, code := f.inspector.Devices(ctx, string(equipment.RoleAP), "", false)
	if code != foundation.OK || len(devs) != 1 || devs[0].LastErrorReason != "client-parse" {
		t.Fatalf("expected AP device to report client-parse, got %+v (%s)", devs, code)
	}
	detail, code := f.inspector.Device(ctx, "Concentrador-Teste", false)
	if code != foundation.OK || detail.Counts["sessions"] == 0 {
		t.Fatalf("expected detailed counts on concentrator, got %+v (%s)", detail, code)
	}
	cfgReport, code := f.inspector.Read(ctx, f.concID, "config", false)
	if code != foundation.OK || cfgReport.Code != string(foundation.OK) || cfgReport.Counts["versions"] != 1 {
		t.Fatalf("expected config read to save 1 version, got %+v (%s)", cfgReport, code)
	}
	f.verifyInspectorCannotExportConfig(ctx, t)
}

func (f *inspectFixture) verifyInspectorCannotExportConfig(ctx context.Context, t *testing.T) {
	t.Helper()
	listResp := f.inspector.authCall(ctx, Request{
		Op: "config.list", Config: &cfgbackup.Input{DeviceID: f.concID},
	})
	if listResp.Code != foundation.OK || listResp.Data == nil ||
		listResp.Data.Config == nil || len(listResp.Data.Config.Versions) != 1 {
		t.Fatalf("expected 1 config version, got %+v", listResp)
	}
	versionID := listResp.Data.Config.Versions[0].ID
	exportResp := f.inspector.authCall(ctx, Request{
		Op:     "config.export",
		Config: &cfgbackup.Input{DeviceID: f.concID, VersionID: versionID, Confirmed: true},
	})
	if exportResp.Code != foundation.Denied || exportResp.Data != nil {
		t.Fatalf("inspector must not access config.export, got code=%s data=%+v", exportResp.Code, exportResp.Data)
	}
}

func (f *inspectFixture) verifyConnsAndEvents(t *testing.T, ctx context.Context) {
	t.Helper()
	f.registry.RecordFirstSample(f.concID, string(equipment.RadioLive), "seed", 42, time.Now().UTC())
	conns, code := f.inspector.Conns(ctx, false)
	if code != foundation.OK || len(conns) == 0 {
		t.Fatalf("expected active connection in conns, got %+v (%s)", conns, code)
	}
	foundConn := false
	for _, c := range conns {
		if c.DeviceID == f.concID && c.Open && c.FirstSample != nil && c.FirstSample.ElapsedMS == 42 {
			foundConn = true
		}
	}
	if !foundConn {
		t.Fatalf("expected concentrator connection with first_sample=42ms, got %+v", conns)
	}
	now := time.Now().UTC()
	if err := f.store.SavePresence(ctx, f.companyID, pulse.Snapshot{
		Network: pulse.NetworkOK,
		Devices: map[string]pulse.DeviceStatus{
			f.concID: {Address: "127.0.0.1", State: pulse.Online, Since: now.Add(-time.Hour), LastReply: now},
		},
	}, now); err != nil {
		t.Fatal(err)
	}
	events, code := f.inspector.Events(ctx, "Concentrador-Teste", 24*time.Hour, "", false)
	if code != foundation.OK || len(events) == 0 {
		t.Fatalf("expected unified events for concentrator, got %+v (%s)", events, code)
	}
}

func TestInspectorRadioPartialAlwaysHasReasonAndGoldenAnonymizes(t *testing.T) {
	fx := newInspectFixture(t)
	ctx := context.Background()
	if code := fx.inspector.Login(ctx, "isolated-inspect-password"); code != foundation.OK {
		t.Fatal(code)
	}
	report := &InspectReadReport{Counts: map[string]int{}}
	applyRadioReadOutcome(&equipment.RadioView{
		APCode:  equipment.RadioCodeDeadlineExceeded,
		Reading: &equipment.RadioReading{DeviceID: fx.apID},
	}, equipment.Job{Code: equipment.Partial}, report, false)
	if report.Reason != string(equipment.RadioCodeDeadlineExceeded) {
		t.Fatalf("expected APCode fallback reason, got %q", report.Reason)
	}

	apText := strings.Join([]string{
		"L07-CPU-BEFORE", "version: 6.49.10 (long-term)", "cpu-load: 5%",
		"L07-INTERFACES",
		` 0  R ;;; Comentário privado`,
		`      name="wlan1" mac-address=AA:BB:CC:DD:EE:01 mode=ap-bridge ssid="Rede-Privada" frequency=5500`,
		"L07-MONITORS", "L07-INTERFACE=wlan1", "status: running-ap", "registered-clients: 1",
		"L07-CPU-DURING", "cpu-load=5",
		"L07-CLIENTS",
		` 0 interface=wlan1 radio-name="Jo\C3\A3o" mac-address=AA:BB:CC:DD:EE:02 signal-strength=-65dBm`,
		"L07-CPU-AFTER", "cpu-load=5", "L07-DONE",
	}, "\n")
	stationText := strings.Join([]string{
		"L07-AVULSO-RESOURCE", "platform: MikroTik", "version: 6.49.10 (long-term)",
		"L07-AVULSO-PACKAGES", " 0   wireless                6.49.10",
		"L07-AVULSO-BOARD", "model: BaseBox 5",
		"L07-AVULSO-HEALTH", "",
		"L07-AVULSO-WIRELESS", ` 0  R name="wlan1" mac-address=AA:BB:CC:DD:EE:01 mode=ap-bridge ssid="Rede-Privada"`,
		"L07-AVULSO-REGISTRATION", "", "L07-AVULSO-DONE",
	}, "\n")
	idText := strings.Join([]string{
		"L07-ID-RESOURCE", "platform: MikroTik", "version: 6.49.10 (long-term)",
		"L07-ID-PACKAGES", " 0   wireless                6.49.10",
		"L07-ID-BOARD", "model: BaseBox 5", "L07-ID-DONE",
	}, "\n")

	apPeer, err := sshfixture.Start(sshfixture.Config{
		ServerVersion: "SSH-2.0-ROSSSH",
		Command: func(cmd string) (string, bool) {
			switch {
			case strings.Contains(cmd, "L07-ID-RESOURCE"):
				return idText, true
			case strings.Contains(cmd, "L07-AVULSO-RESOURCE"):
				return stationText, true
			case strings.Contains(cmd, "L07-CPU-BEFORE"):
				return apText, true
			default:
				return "", false
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer apPeer.Close()

	fx.remote.peer = apPeer
	localAP := fx.enrollAndPinDevice(t, "AP-Golden", "127.0.0.1", equipment.RoleAP)
	golden, code := fx.inspector.ReadRadioGolden(ctx, localAP)
	if code != foundation.OK || golden == nil || !golden.Captured || golden.Code != string(equipment.OK) {
		t.Fatalf("golden failed: code=%s report=%+v", code, golden)
	}
	for _, secret := range []string{"Rede-Privada", "Comentário privado", "Jo", "AA:BB:CC:DD:EE:01", "AA:BB:CC:DD:EE:02"} {
		if strings.Contains(golden.Golden, secret) {
			t.Fatalf("secret %q leaked in golden:\n%s", secret, golden.Golden)
		}
	}
	if !strings.Contains(golden.Golden, `cliente01-\C3\A3`) || !strings.Contains(golden.Golden, ";;; [omitido]") {
		t.Fatalf("expected anonymized escape and comment marker, got:\n%s", golden.Golden)
	}
}
