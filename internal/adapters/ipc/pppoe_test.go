package ipc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
	"infradesktop/internal/testsupport/testwait"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type ppJourney struct {
	root   string
	auth   *access.Service
	server *Server
	t      *testing.T
	store  *storage.Store
	svc    *equipment.Service
	client *AccountClient
	peer   *sshfixture.Server
	device string
	mode   atomic.Int32
}

func newPPJourney(t *testing.T, configs ...sshfixture.Config) *ppJourney {
	t.Helper()
	j := &ppJourney{t: t, device: uuid.NewString()}
	root := t.TempDir()
	j.root = root
	if os.Chmod(root, 0700) != nil {
		t.Fatal("chmod")
	}
	for _, n := range []string{"runtime", "state", "client"} {
		if e := os.Mkdir(filepath.Join(root, n), 0700); e != nil {
			t.Fatal(e)
		}
	}
	st := openPPStateFromTemplate(t, filepath.Join(root, "state"))
	j.store = st
	cfg := sshfixture.Config{PPPoE: func() string {
		if j.mode.Load() == 1 {
			return "H\t1\t50000\t7.26\t2d1h1s\nZ\t0\trows\n"
		}
		return "H\t1\t2\t7.26\t2d1h1s\nR\t*1\t1\tcanary-login\t198.51.100.1\tcanary-caller\t1h1s\nR\t*2\t2\tcanary-login\t198.51.100.2\tcanary-caller2\t1h1s\nZ\t2\tcomplete\t2d1h1s\n"
	}}
	if len(configs) > 0 {
		cfg = configs[0]
	}
	peer, e := sshfixture.Start(cfg)
	if e != nil {
		t.Fatal(e)
	}
	j.peer = peer
	uid := uint32(os.Getuid())
	a := access.New(st, testCrypto, time.Now, uid, "pp-active", st)
	j.auth = a
	j.svc = equipment.New(a, st, vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{8}, 32), nil }), routerssh.Adapter{}, testEquipmentIDs{}, time.Now)
	server, e := ListenAccess(filepath.Join(root, "runtime"), uid, a, foundation.Status{Instance: "pp"}, st.Close)
	if e != nil {
		t.Fatal(e)
	}
	j.server = server
	AttachEquipment(server, j.svc)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx) }()
	t.Cleanup(func() {
		peer.Close()
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	j.client = NewAccountClient(filepath.Join(root, "runtime"), filepath.Join(root, "client"), uid)
	call := func(q Request) {
		r := j.client.Call(context.Background(), q)
		if r.Code != foundation.OK {
			t.Fatal(q.Op, r.Code)
		}
	}
	call(Request{Op: "access.login", Name: "synthetic", Password: "synthetic PPPoE password"})
	r := j.client.Call(context.Background(), Request{
		Op: "inventory.enroll", ExpectedProfile: j.client.profile, ExpectedActivation: j.client.activation,
		Equipment: &EquipmentInput{
			ID: j.device, Operation: uuid.NewString(), Name: "Synthetic router", Address: "127.0.0.1",
			Port: peer.Port(), Transport: equipment.TransportSSH, User: "reader", Secret: sshfixture.Password,
		},
	})
	if r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	c := st.UpdateEquipment(context.Background(), j.client.profile, func(s *equipment.State) equipment.Code {
		for i := range s.Devices {
			if s.Devices[i].ID == j.device {
				s.Devices[i].Fingerprint = peer.Fingerprint()
				s.Devices[i].Revision = 2
			}
		}
		return equipment.OK
	})
	if c != equipment.OK {
		t.Fatal(c)
	}
	return j
}
func (j *ppJourney) call(op string, in equipment.PPInput, want foundation.Code) Response {
	j.t.Helper()
	r := j.client.Call(context.Background(), Request{Op: op, ExpectedProfile: j.client.profile, ExpectedActivation: j.client.activation, PPPoE: &in})
	if r.Code != want {
		j.t.Fatalf("%s got %s want %s", op, r.Code, want)
	}
	return r
}
func (j *ppJourney) collect(op string) *equipment.PPObservation {
	waitBeforeCollect(j)
	r := j.call("pppoe.collect-start", equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: op}, foundation.OK)
	id := r.Data.PPPoE.Job.ID
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r = j.call("pppoe.collect-status", equipment.PPInput{JobID: id}, foundation.OK)
		if r.Data.PPPoE.Job.State != "RUNNING" && fixtureJobReleased(j.svc, id) {
			if r.Data.PPPoE.Job.Code != equipment.OK && !(j.mode.Load() == 1 && r.Data.PPPoE.Job.Code == equipment.Limit && r.Data.PPPoE.Job.State == "FAILED") {
				j.t.Fatal(r.Data.PPPoE.Job)
			}
			return j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK).Data.PPPoE.Current
		}
		time.Sleep(time.Millisecond)
	}
	j.t.Fatal("job deadline")
	return nil
}
func assertPPExportSanitized(t *testing.T, ex Response, fp string) {
	t.Helper()
	b, _ := json.Marshal(ex)
	for _, canary := range []string{"canary-login", "198.51.100.", "canary-caller", fp, "local-fixture-only"} {
		if bytes.Contains(b, []byte(canary)) {
			t.Fatal("export leaked", canary)
		}
	}
	for _, row := range ex.Data.PPPoE.ExportRows {
		if row.State != "ONLINE" || !row.Uptime.Known || row.Duplicates != 2 {
			t.Fatal("sanitized fields lost", row)
		}
	}
}

func fillMaxPPPOperations(t *testing.T, j *ppJourney) {
	t.Helper()
	c := j.store.UpdateEquipment(context.Background(), j.client.profile, func(s *equipment.State) equipment.Code {
		for len(s.Operations) < equipment.MaxOperations {
			s.Operations = append(s.Operations, equipment.Operation{
				ID: uuid.NewString(), Stamp: "synthetic-fill", Entity: uuid.NewString(),
			})
		}
		return equipment.OK
	})
	if c != equipment.OK {
		t.Fatal(c)
	}
}

func TestPPPoERealClientPersistenceReplayAndQuota(t *testing.T) {
	t.Parallel()
	j := newPPJourney(t)
	op := uuid.NewString()
	a := j.collect(op)
	if a == nil || a.Count != 2 {
		t.Fatal(a)
	}
	auth, commands := j.peer.Auth.Load(), j.peer.Commands.Load()
	ref := equipment.PPInput{DeviceID: j.device, ObservationID: a.ID, ReferenceID: uuid.NewString(), Operation: uuid.NewString()}
	j.call("pppoe.reference-save", ref, foundation.OK)
	j.call("pppoe.reference-save", ref, foundation.OK)
	j.call("pppoe.sessions-list", equipment.PPInput{DeviceID: j.device, ObservationID: a.ID, Query: &equipment.PPQuery{Duplicates: true}}, foundation.OK)
	j.call("pppoe.session-get", equipment.PPInput{DeviceID: j.device, ObservationID: a.ID, RowID: uuid.NewString()}, foundation.Code(equipment.ObservationMissing))
	j.call("pppoe.compare", equipment.PPInput{DeviceID: j.device, BaseID: a.ID, TargetID: a.ID}, foundation.OK)
	exKey := base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	ex := j.call("pppoe.export-page", equipment.PPInput{DeviceID: j.device, TargetID: a.ID, ExportKey: exKey}, foundation.OK)
	assertPPExportSanitized(t, ex, j.peer.Fingerprint())
	if j.peer.Auth.Load() != auth || j.peer.Commands.Load() != commands {
		t.Fatal("local actions connected")
	}
	j.mode.Store(1)
	last := j.collect(uuid.NewString())
	if last.ID != a.ID {
		t.Fatal("limited replaced last good")
	}
	cur := j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK).Data.PPPoE
	if cur.Attempt.Quality.Status != "limited" || cur.Current.Provenance.Ended != a.Provenance.Ended {
		t.Fatal(cur)
	}
	// Fill the SAME ledger synthetically; no new ledger or pruning.
	fillMaxPPPOperations(t, j)
	j.mode.Store(0)
	j.collect(uuid.NewString())
	auth = j.peer.Auth.Load()
	// Reads still work at the mutation ceiling; the saved mutation replay is stable.
	j.collect(uuid.NewString())
	if j.peer.Auth.Load() != auth+1 {
		t.Fatal("read at mutation ceiling did not perform exactly one authenticated collection")
	}
	j.call("pppoe.reference-delete", equipment.PPInput{DeviceID: j.device, ReferenceID: ref.ReferenceID, Operation: uuid.NewString()}, foundation.Code(equipment.Limit))
	j.call("pppoe.reference-save", ref, foundation.OK)
	// After restart a deliberate submission is a fresh read, even with old ID.
	j.svc.Close()
	keyFn := func() ([]byte, error) { return bytes.Repeat([]byte{8}, 32), nil }
	j.svc = equipment.New(j.auth, j.store, vault.New(keyFn), routerssh.Adapter{}, testEquipmentIDs{}, time.Now)
	AttachEquipment(j.server, j.svc)
	auth = j.peer.Auth.Load()
	j.collect(op)
	if j.peer.Auth.Load() != auth+1 {
		t.Fatal("fresh deliberate read after restart did not run once")
	}

}
func TestPPPoERecursiveSchemaAndCursor(t *testing.T) {
	t.Parallel()
	j := newPPJourney(t)
	a := j.collect(uuid.NewString())
	// The D baseline already collects active rows plus optional context. The
	// property here is that schema/cursor evaluation adds no remote command.
	commandsBeforeCursor := j.peer.Commands.Load()
	q := Request{Version: 1, RequestID: "schema", ContractRevision: ProductRevision, Op: "pppoe.sessions-list", Capability: strings.Repeat("a", 64), Session: "s", Profile: j.client.profile, Activation: j.client.activation, ExpectedProfile: j.client.profile, ExpectedActivation: j.client.activation, PPPoE: &equipment.PPInput{DeviceID: j.device, ObservationID: a.ID, Query: &equipment.PPQuery{}}}
	b, _ := json.Marshal(q)
	if _, c := validate(b); c != foundation.OK {
		t.Fatal("schema positive control", c)
	}
	for _, body := range []string{strings.Replace(string(b), `"query":{`, `"query":{"search":null,`, 1), strings.Replace(string(b), `"query":{`, `"query":{"search":"x","search":"y",`, 1), strings.Replace(string(b), `"query":{`, `"query":{"shell":"forbidden",`, 1)} {
		if _, c := validate([]byte(body)); c != foundation.Invalid {
			t.Fatal("nested invalid accepted", c)
		}
	}
	server := &Server{}
	q.PPPoE.Query.Search = strings.Repeat("é", 80)
	q.PPPoE.Query.Sort = "login"
	cursor := server.ppCursor(q, 2048)
	if len(cursor) > 512 {
		t.Fatal(len(cursor))
	}
	q.PPPoE.Cursor = cursor
	if n, ok := server.ppOffset(q); !ok || n != 2048 {
		t.Fatal(n, ok)
	}
	q.PPPoE.Query.Search = "other"
	if _, ok := server.ppOffset(q); ok {
		t.Fatal("cross-query cursor accepted")
	}
	if j.peer.Commands.Load() != commandsBeforeCursor {
		t.Fatal(fmt.Sprint(j.peer.Commands.Load()))
	}
}

func TestPPPoEJobSlotsAndInterruptedCurrent(t *testing.T) {
	t.Parallel()
	j := newPPJourney(t)
	for i := 0; i < equipment.MaxJobs; i++ {
		j.collect(uuid.NewString())
	}
	r := j.call("pppoe.collect-start", equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString()}, foundation.Code(equipment.Limit))
	if r.ErrorDetail == nil || r.ErrorDetail.Reason != "job_slots" {
		t.Fatal("wrong quota cause", r.ErrorDetail)
	}
	// Persist a synthetic STARTED receipt/attempt, then reopen the service epoch.
	op := uuid.NewString()
	job := uuid.NewString()
	in := equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: op, WorkerEpoch: "previous-daemon"}
	if _, _, c := j.store.ReservePPCollection(context.Background(), j.client.profile, in, "synthetic-interrupted", job); c != equipment.OK {
		t.Fatal(c)
	}
	auths := j.peer.Auth.Load()
	cur := j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK).Data.PPPoE
	if cur.Attempt.State != "INTERRUPTED" || cur.Attempt.Code != "JOB_INTERRUPTED" || cur.Current == nil {
		t.Fatal("phantom running attempt", cur.Attempt)
	}
	if j.peer.Auth.Load() != auths {
		t.Fatal("read reconciled by network")
	}
}
func TestReadReplayOnlyWhileActive(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	released := false
	j := newPPJourney(t, sshfixture.Config{Hold: hold, PPRows: 1})
	defer func() {
		if !released {
			close(hold)
		}
	}()
	in := equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString()}
	first := j.call("pppoe.collect-start", in, foundation.OK).Data.PPPoE.Job
	again := j.call("pppoe.collect-start", in, foundation.OK).Data.PPPoE.Job
	if first.ID != again.ID {
		t.Fatal("active read started twice")
	}
	other := in
	other.Scope = equipment.PDCatalog
	j.call("pppoe.diagnostic-start", other, foundation.Code(equipment.Revision))
	close(hold)
	released = true
	deadline := testwait.Limit(t)
	for {
		job := j.call("pppoe.collect-status", equipment.PPInput{JobID: first.ID}, foundation.OK).Data.PPPoE.Job
		if job.State != "RUNNING" {
			if job.Code != equipment.OK {
				t.Fatal(job)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("held read did not complete")
		}
		time.Sleep(time.Millisecond)
	}
	if j.peer.PPCalls.Load() != 1 || j.peer.Commands.Load() != 2 || j.peer.Auth.Load() != 1 {
		t.Fatal("active read repeated collection or enrichment")
	}
	next := j.collect(in.Operation)
	if next == nil || j.peer.PPCalls.Load() != 2 || j.peer.Commands.Load() != 4 || j.peer.Auth.Load() != 2 {
		t.Fatal("completed read was durably replayed")
	}
}

type l06cPublicationAuthorization struct {
	equipment.Authorizer
	armed     atomic.Bool
	attempted chan equipment.Code
}

func (a *l06cPublicationAuthorization) WithAuthorization(ctx context.Context, uid uint32, q access.Command, fn func(uint64) equipment.Code) equipment.Code {
	c := a.Authorizer.WithAuthorization(ctx, uid, q, fn)
	// Worker checks/watchers use the20s network context. The separate publish
	// authorization has its own3s deadline. This observes denial without cancelling
	// a worker or granting authority to a revoked session.
	if until, ok := ctx.Deadline(); ok && a.armed.Load() && time.Until(until) <= equipment.PPPersistenceBudget {
		select {
		case a.attempted <- c:
		default:
		}
	}
	return c
}
func TestRevokedBeforePublication(t *testing.T) {
	t.Parallel()
	hold := make(chan struct{})
	released := false
	j := newPPJourney(t, sshfixture.Config{Hold: hold, PPRows: 1})
	defer func() {
		if !released {
			close(hold)
		}
	}()
	observed := &l06cPublicationAuthorization{Authorizer: j.auth, attempted: make(chan equipment.Code, 1)}
	j.svc.Close() // No jobs exist yet. Never close/cancel the job under test.
	j.svc = equipment.New(observed, j.store, vault.New(func() ([]byte, error) { return bytes.Repeat([]byte{8}, 32), nil }), routerssh.Adapter{}, testEquipmentIDs{}, time.Now)
	AttachEquipment(j.server, j.svc)
	profile := j.client.profile
	j.call("pppoe.collect-start", equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString()}, foundation.OK)
	deadline := time.Now().Add(3 * time.Second)
	for j.peer.Commands.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if j.peer.Commands.Load() != 1 {
		t.Fatal("remote read barrier")
	}
	observed.armed.Store(true)
	if r := j.client.Call(context.Background(), Request{Op: "access.logout"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	close(hold)
	released = true
	select {
	case c := <-observed.attempted:
		if c == equipment.OK {
			t.Fatal("revoked publication authorized")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not reach publication authorization")
	}
	if r := j.client.Call(context.Background(), Request{Op: "access.login", Name: "synthetic", Password: "synthetic PPPoE password"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	if r := j.client.Call(context.Background(), Request{Op: "company.select", Name: profile}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	cur := j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK)
	if cur.Data.PPPoE.Current != nil {
		t.Fatal("published after effective logout")
	}
}
