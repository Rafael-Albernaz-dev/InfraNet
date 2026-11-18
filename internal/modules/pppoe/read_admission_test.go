package pppoe

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type admissionIDs struct {
	n atomic.Uint64
}

func (a *admissionIDs) ID() (string, Code) {
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", a.n.Add(1)), OK
}

type admissionVault struct{ Vault }

func (admissionVault) Ready(string, string, []byte) bool { return true }
func (admissionVault) Open(string, string, string, uint64, []byte, []byte) (string, Code) {
	return "synthetic-secret", OK
}

type admissionStore struct {
	ppReviewStore
	target      PPTarget
	observation *PPObservation
	row         PPRow
}

func (s *admissionStore) ReadPPTarget(context.Context, string, string, bool) (PPTarget, Code) {
	return s.target, OK
}
func (s *admissionStore) PPCurrent(context.Context, string, string) (PPView, Code) {
	return PPView{Current: s.observation}, OK
}
func (s *admissionStore) PPSession(context.Context, string, PPInput) (PPView, Code) {
	return PPView{Rows: []PPRow{s.row}}, OK
}
func (s *admissionStore) SavePPPCatalog(context.Context, string, Device, uint64, *PPReadResult) Code {
	return OK
}
func (s *admissionStore) SaveDeviceMonitoring(context.Context, string, Device, uint64, *PPReadResult) Code {
	return OK
}

type blockingReadRemote struct {
	Remote
	mu      sync.Mutex
	started map[string]chan struct{}
	release chan struct{}
}

func (r *blockingReadRemote) ReadPP(_ context.Context, req PPReadRequest) (*PPReadResult, Code) {
	req.Secret = ""
	r.mu.Lock()
	ch := r.started[req.Scope]
	r.mu.Unlock()
	if ch != nil {
		close(ch)
	}
	<-r.release
	return &PPReadResult{Scope: req.Scope, Rows: []PPReadRow{}, PayloadBytes: 64, MetadataBytes: 64}, OK
}

func newAdmissionFixture(t *testing.T) (*Service, *inventory.Service, *blockingReadRemote, Device, string, string) {
	t.Helper()
	devID := "00000000-0000-4000-8000-000000000010"
	obsID := "00000000-0000-4000-8000-000000000020"
	rowID := "00000000-0000-4000-8000-000000000030"
	d := Device{
		ID: devID, Revision: 1, Active: true, Transport: equipment.TransportSSH,
		Address: "198.51.100.10", Port: 22, Fingerprint: "SHA256:synthetic", CredentialID: devID,
	}
	obs := &PPObservation{
		ID: obsID, DeviceID: devID,
		Provenance: PPProvenance{
			Epoch: "epoch", Connection: PPConnection(d), Revision: 1,
			CredentialRevision: 1, Sample: PPInterval{Known: true, Min: 1, Max: 2},
		},
	}
	row := PPRow{
		ID: rowID, RemoteID: "*1", SessionID: "1", Login: "u1", State: "ONLINE",
		Uptime: PPInterval{Known: true, Min: int64(time.Minute), Max: int64(time.Minute + time.Second)},
	}
	target := PPTarget{Device: d, Credential: SealedCredential{Metadata: Credential{ID: devID, Revision: 1}}}
	store := &admissionStore{target: target, observation: obs, row: row}
	remote := &blockingReadRemote{
		started: map[string]chan struct{}{
			"live": make(chan struct{}), equipment.PPPCatalogScope: make(chan struct{}), "operations": make(chan struct{}),
		},
		release: make(chan struct{}),
	}
	inv := inventory.New(ppReviewAuth{}, store, admissionVault{}, remote, &admissionIDs{}, time.Now)
	inv.Epoch = "epoch"
	t.Cleanup(func() {
		select {
		case <-remote.release:
		default:
			close(remote.release)
		}
		inv.Close()
	})
	return New(inv, nil), inv, remote, d, obsID, rowID
}

func TestDifferentReadScopesCoexistOnSameDeviceAndSameScopeDeduplicates(t *testing.T) {
	svc, inv, remote, d, obsID, rowID := newAdmissionFixture(t)
	scope := access.Command{Profile: "x", ExpectedProfile: "x", Activation: "a", ExpectedActivation: "a"}
	q := Command{Op: "pppoe.read-start", Authority: 1, Scope: scope}
	liveIn := PPInput{
		DeviceID: d.ID, Revision: 1, Operation: "00000000-0000-4000-8000-000000000101",
		Scope: "live", ObservationID: obsID, RowIDs: []string{rowID},
	}
	catIn := PPInput{
		DeviceID: d.ID, Revision: 1, Operation: "00000000-0000-4000-8000-000000000102",
		Scope: equipment.PPPCatalogScope,
	}
	opsIn := PPInput{
		DeviceID: d.ID, Revision: 1, Operation: "00000000-0000-4000-8000-000000000103",
		Scope: "operations",
	}

	vLive, cLive := svc.HandlePP(context.Background(), q, liveIn)
	vCat, cCat := svc.HandlePP(context.Background(), q, catIn)
	vOps, cOps := svc.HandlePP(context.Background(), q, opsIn)
	if cLive != OK || cCat != OK || cOps != OK {
		t.Fatalf("different scopes blocked on same device: live=%s cat=%s ops=%s", cLive, cCat, cOps)
	}
	if vLive.Job.ID == vCat.Job.ID || vCat.Job.ID == vOps.Job.ID || vLive.Job.ID == vOps.Job.ID {
		t.Fatalf("distinct scopes shared job IDs: %s %s %s", vLive.Job.ID, vCat.Job.ID, vOps.Job.ID)
	}
	for name, ch := range remote.started {
		select {
		case <-ch:
		case <-time.After(2 * time.Second):
			t.Fatalf("scope %s did not start concurrently", name)
		}
	}

	replay, cReplay := svc.HandlePP(context.Background(), q, liveIn)
	if cReplay != OK || replay.Job.ID != vLive.Job.ID {
		t.Fatalf("same operation replay did not deduplicate: code=%s job=%v", cReplay, replay.Job)
	}
	dupLive := liveIn
	dupLive.Operation = "00000000-0000-4000-8000-000000000104"
	if _, cDup := svc.HandlePP(context.Background(), q, dupLive); cDup != access.Busy {
		t.Fatalf("expected BUSY for concurrent duplicate scope+device, got %s", cDup)
	}
	dupCat := catIn
	dupCat.Operation = "00000000-0000-4000-8000-000000000105"
	if _, cDup := svc.HandlePP(context.Background(), q, dupCat); cDup != access.Busy {
		t.Fatalf("expected BUSY for concurrent duplicate catalog+device, got %s", cDup)
	}
	close(remote.release)
	inv.WG.Wait()
}
