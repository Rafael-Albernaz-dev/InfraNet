package ipc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type continuousDaemon struct {
	root       string
	runtimeDir string
	stateDir   string
	clientDir  string
	sessionDir string
	uid        uint32
	cancel     context.CancelFunc
	done       chan error
	store      *storage.Store
}

func startContinuousDaemon(t *testing.T, root string, now *time.Time, activation string) *continuousDaemon {
	t.Helper()
	d := &continuousDaemon{
		root:       root,
		runtimeDir: filepath.Join(root, "runtime"),
		stateDir:   filepath.Join(root, "state"),
		clientDir:  filepath.Join(root, "client"),
		sessionDir: filepath.Join(root, "xdg"),
		uid:        uint32(os.Getuid()),
	}
	for _, dir := range []string{d.runtimeDir, d.stateDir, d.clientDir, d.sessionDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	st, err := storage.Open(d.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	d.store = st
	vlt := vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{7}, 32), nil })
	account := access.New(st, testCrypto, func() time.Time { return *now }, d.uid, activation, st)
	equip := equipment.New(account, st, vlt, nil, testEquipmentIDs{}, func() time.Time { return *now })
	srv, err := ListenAccess(d.runtimeDir, d.uid, account, foundation.Status{Instance: activation}, st.Close)
	if err != nil {
		t.Fatal(err)
	}
	AttachEquipment(srv, equip)
	AttachInspect(srv, InspectHooks{
		ActiveCompany: func(ctx context.Context) (string, string) {
			s, c := st.Read(ctx)
			if c != access.OK || s.Account == nil {
				return "", ""
			}
			for _, co := range s.Companies {
				if co.ID == s.Account.Profile {
					return co.ID, co.Name
				}
			}
			return s.Account.Profile, ""
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.done = make(chan error, 1)
	go func() { d.done <- srv.Serve(ctx) }()
	return d
}

func (d *continuousDaemon) stop(t *testing.T) {
	t.Helper()
	d.cancel()
	if err := <-d.done; err != nil {
		t.Fatalf("daemon stop: %v", err)
	}
}

func TestAccountClientResumesLiveReadAfterDaemonRestart(t *testing.T) {
	root := mustShortTempDir(t, "id-cont-")
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	d1 := startContinuousDaemon(t, root, &now, "act-1")
	ctx := context.Background()
	client := NewAccountClient(d1.runtimeDir, d1.clientDir, d1.uid)
	reg := Request{Op: "access.register", Name: "tech", Password: "continuous-test-password"}
	if r := client.Call(ctx, reg); r.Code != foundation.OK {
		t.Fatalf("register: %s", r.Code)
	}
	login := Request{
		Op: "access.login", Name: "tech", Password: "continuous-test-password", Remember: true,
	}
	if r := client.Call(ctx, login); r.Code != foundation.OK {
		t.Fatalf("login: %s", r.Code)
	}
	created := client.Call(ctx, Request{Op: "company.create", Name: "ISP"})
	if created.Code != foundation.OK || len(created.Data.Companies) == 0 {
		t.Fatalf("company.create: %s", created.Code)
	}
	companyID := created.Data.Companies[0].ID
	if r := client.Call(ctx, Request{Op: "company.select", Name: companyID}); r.Code != foundation.OK {
		t.Fatalf("company.select: %s", r.Code)
	}
	oldAct := client.activation
	rememberedPath := filepath.Join(d1.clientDir, "remembered")
	past := time.Date(2026, 11, 5, 15, 0, 0, 0, time.UTC)
	if err := os.Chtimes(rememberedPath, past, past); err != nil {
		t.Fatal(err)
	}

	d1.stop(t)
	d2 := startContinuousDaemon(t, root, &now, "act-2")
	t.Cleanup(func() { d2.stop(t) })

	read := client.Call(ctx, Request{
		Op: "inventory.list", ExpectedProfile: companyID, ExpectedActivation: oldAct,
		Equipment: &EquipmentInput{},
	})
	if read.Code != foundation.OK {
		t.Fatalf("live read after daemon restart failed: %s", read.Code)
	}
	info, err := os.Stat(rememberedPath)
	if err != nil || !info.ModTime().After(past) {
		t.Fatalf("remembered file was not refreshed on resume: err=%v mod=%v", err, info.ModTime())
	}
	assertNoWriteRetryOrResumeWithoutGrant(t, ctx, root, &now, d2, companyID)
}

func assertNoWriteRetryOrResumeWithoutGrant(
	t *testing.T, ctx context.Context, root string, now *time.Time, running *continuousDaemon, companyID string,
) {
	t.Helper()
	writeClient := NewAccountClient(running.runtimeDir, running.clientDir, running.uid)
	if r := writeClient.Call(ctx, Request{Op: "access.bootstrap"}); r.Code != foundation.OK || !r.Data.Authenticated {
		t.Fatalf("bootstrap write client: %s", r.Code)
	}
	if retryableAfterResume(Request{Op: "radio.start", Radio: &equipment.RadioInput{Bind: &equipment.CPEBindInput{}}}) {
		t.Fatal("cpe-bind must never auto-retry after resume")
	}
	if !retryableAfterResume(Request{Op: "radio.start", Radio: &equipment.RadioInput{Mode: equipment.RadioLive}}) {
		t.Fatal("radio live read must be retryable after resume")
	}
	noGrantDir := filepath.Join(root, "nogrant")
	if err := os.MkdirAll(noGrantDir, 0700); err != nil {
		t.Fatal(err)
	}
	noGrant := NewAccountClient(running.runtimeDir, noGrantDir, running.uid)
	noGrant.session = "0000000000000000000000000000000000000000000000000000000000000000"
	noGrant.profile = companyID
	noGrant.activation = "act-1"
	// Publish the expired credentials the daemon would have seen before restarting.
	noGrant.publishAccountState()
	if r := noGrant.Call(ctx, Request{
		Op: "inventory.list", ExpectedProfile: companyID, ExpectedActivation: "act-1",
		Equipment: &EquipmentInput{},
	}); r.Code != foundation.Unauthenticated {
		t.Fatalf("client without grant expected UNAUTHENTICATED, got %s", r.Code)
	}
}

func TestInspectorValidAfterNineHoursAndResumesAfterRestart(t *testing.T) {
	root := mustShortTempDir(t, "id-insp9h-")
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	d1 := startContinuousDaemon(t, root, &now, "act-1")
	ctx := context.Background()
	gui := NewAccountClient(d1.runtimeDir, d1.clientDir, d1.uid)
	reg := Request{Op: "access.register", Name: "tech", Password: "continuous-test-password"}
	if r := gui.Call(ctx, reg); r.Code != foundation.OK {
		t.Fatalf("register: %s", r.Code)
	}
	login := Request{
		Op: "access.login", Name: "tech", Password: "continuous-test-password", Remember: true,
	}
	if r := gui.Call(ctx, login); r.Code != foundation.OK {
		t.Fatalf("login: %s", r.Code)
	}
	created := gui.Call(ctx, Request{Op: "company.create", Name: "ISP"})
	if created.Code != foundation.OK || len(created.Data.Companies) == 0 {
		t.Fatalf("company.create: %s", created.Code)
	}
	if r := gui.Call(ctx, Request{Op: "company.select", Name: created.Data.Companies[0].ID}); r.Code != foundation.OK {
		t.Fatalf("company.select: %s", r.Code)
	}

	insp := NewInspectClient(d1.runtimeDir, d1.sessionDir, d1.clientDir, d1.uid)
	st, code := insp.Status(ctx)
	if code != foundation.OK || !st.Authenticated {
		t.Fatalf("initial inspector status via grant: %+v (%s)", st, code)
	}
	now = now.Add(9 * time.Hour)
	inspAfter9h := NewInspectClient(d1.runtimeDir, d1.sessionDir, d1.clientDir, d1.uid)
	st, code = inspAfter9h.Status(ctx)
	if code != foundation.OK || !st.Authenticated {
		t.Fatalf("inspector status failed after 9h: %+v (%s)", st, code)
	}

	d1.stop(t)
	d2 := startContinuousDaemon(t, root, &now, "act-2")
	t.Cleanup(func() { d2.stop(t) })

	// Stale infranet-inspect.session is still on disk; commands must auto-resume via grant.
	inspAfterRestart := NewInspectClient(d2.runtimeDir, d2.sessionDir, d2.clientDir, d2.uid)
	if _, code := inspAfterRestart.Devices(ctx, "", "", false); code != foundation.OK {
		t.Fatalf("inspector devices after daemon restart with stale session: %s", code)
	}
	inspStatusRestart := NewInspectClient(d2.runtimeDir, d2.sessionDir, d2.clientDir, d2.uid)
	st, code = inspStatusRestart.Status(ctx)
	if code != foundation.OK || !st.Authenticated {
		t.Fatalf("inspector status after daemon restart: %+v (%s)", st, code)
	}
}
