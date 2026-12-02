package ipc

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestTwoCollectorPCsReadIndependentCompaniesDuringWrite(t *testing.T) {
	store, first, second := collectorCompanyPair(t)
	call := func(a *AccountClient) Response {
		query := a.CollectorHealthQuery()
		return a.Call(t.Context(), Request{
			Op: "inventory.counters", ExpectedProfile: query.profile, ExpectedActivation: query.activation, Equipment: &EquipmentInput{},
		})
	}
	for _, client := range []*AccountClient{first, second} {
		// Collection workers open both registered companies before the steady-state probe.
		if r := call(client); r.Code != foundation.OK {
			t.Fatalf("open company before measuring lock contention: %s", r.Code)
		}
	}
	waits := make([]time.Duration, 8)
	for i := range waits {
		holding, written := holdCollectorCompanyWrite(t, store, first.CollectorHealthQuery().profile)
		select {
		case <-holding:
		case code := <-written:
			t.Fatalf("writer did not start: %s", code)
		}
		same := make(chan Response, 1)
		go func() { same <- call(first) }()
		started := time.Now()
		other := call(second)
		waits[i] = time.Since(started)
		if code := <-written; code != equipment.OK {
			t.Fatal(code)
		}
		if a := <-same; a.Code != foundation.OK || other.Code != foundation.OK {
			t.Fatalf("PC A: %s, PC B: %s", a.Code, other.Code)
		}
	}
	slices.Sort(waits)
	p95 := waits[len(waits)-1]
	t.Logf("two relay machine identities, two companies, eight samples: PC B p95=%v during PC A company write, samples=%v", p95, waits)
	if p95 > 100*time.Millisecond {
		t.Fatalf("other company's read exceeded the 100ms lock budget")
	}
}

func holdCollectorCompanyWrite(t *testing.T, store *storage.Store, company string) (<-chan struct{}, <-chan equipment.Code) {
	t.Helper()
	holding, done := make(chan struct{}), make(chan equipment.Code, 1)
	go func() {
		done <- store.UpdateEquipment(t.Context(), company, func(*equipment.State) equipment.Code {
			close(holding)
			time.Sleep(150 * time.Millisecond)
			return equipment.OK
		})
	}()
	return holding, done
}

func collectorCompanyPair(t *testing.T) (*storage.Store, *AccountClient, *AccountClient) {
	t.Helper()
	ctx := t.Context()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	dirs := makeAccountIntegrationDirs(t, root)
	store, err := storage.OpenCollector(dirs["state"])
	if err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	svc := access.New(store, testCrypto, time.Now, uid, "activation")
	server, err := ListenAccess(dirs["runtime"], uid, svc, foundation.Status{Instance: "collector"}, store.Close)
	if err != nil {
		store.Close()
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	const secret = "synthetic collector company password"
	if _, code := svc.Handle(ctx, uid, access.Command{Op: "access.register", Name: "fixture", Password: secret}); code != access.OK {
		t.Fatal(code)
	}
	a, b := registerRelayTestMachines(t, ctx, store, security.Crypto{})
	safe := vault.New(nil)
	server.AttachCollectorTransfer(dirs["state"], store, safe)
	AttachEquipment(server, equipment.New(svc, store, safe, nil, testEquipmentIDs{}, time.Now))
	if err := server.EnableCollectorRelay(dirs["state"]); err != nil {
		t.Fatal(err)
	}
	first := newRelayFixtureAccount(t, dirs["runtime"], a)
	second := newRelayFixtureAccount(t, dirs["runtime"], b)
	openCollectorCompany(t, first, secret, "First company")
	openCollectorCompany(t, second, secret, "Second company")
	return store, first, second
}

func openCollectorCompany(t *testing.T, client *AccountClient, password, name string) {
	t.Helper()
	ctx := t.Context()
	company := uuid.NewString()
	for _, q := range []Request{
		{Op: "access.login", Name: "fixture", Password: password},
		{Op: "company.create", Name: name, Operation: company},
		{Op: "company.select", Name: company},
	} {
		if r := client.Call(ctx, q); r.Code != foundation.OK {
			t.Fatalf("%s: %s", q.Op, r.Code)
		}
	}
}
