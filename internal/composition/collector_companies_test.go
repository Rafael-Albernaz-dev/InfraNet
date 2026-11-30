package composition

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func TestCollectorKeepsBothCompaniesSamplingAcrossIndependentSelections(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.OpenCollector(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	const uid = 1000
	auth := access.New(store, security.Crypto{}, time.Now, uid, "local", store)
	call := func(q access.Command) access.View {
		t.Helper()
		v, c := auth.Handle(ctx, uid, q)
		if c != access.OK {
			t.Fatalf("%s: %s", q.Op, c)
		}
		return v
	}
	const name, password = "Sintetico", "collector fixture password"
	call(access.Command{Op: "access.register", Name: name, Password: password})
	if c := store.Update(ctx, func(st *access.State) access.Code {
		st.Machines = []access.Machine{{ID: "pc-a"}, {ID: "pc-b"}}
		return access.OK
	}); c != access.OK {
		t.Fatal(c)
	}
	a := access.Command{Owner: "a", MachineID: "pc-a", Op: "access.login", Name: name, Password: password}
	b := access.Command{Owner: "b", MachineID: "pc-b", Op: "access.login", Name: name, Password: password, KeepGrants: true}
	apply := func(q *access.Command, v access.View) {
		if v.Session != "" {
			q.Session = v.Session
		}
		q.Profile, q.Activation = v.Profile, v.Activation
	}
	apply(&a, call(a))
	apply(&b, call(b))
	ids := seedCollectorCompanies(t, ctx, store, func(id string) {
		a.Op, a.Operation, a.Name = "company.create", id, id
		apply(&a, call(a))
	})
	a.Op, a.Name = "company.select", ids[0]
	apply(&a, call(a))
	b.Op, b.Name = "company.select", ids[1]
	apply(&b, call(b))

	rounds := &collectorRounds{companies: make(map[string]companyRounds)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		rounds.run(ctx, store, startCollectorPingTest)
	}()
	defer func() { cancel(); <-done }()
	units := make([]*storage.Store, len(ids))
	for i, id := range ids {
		units[i], err = store.OpenCollectionCompany(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
	}
	first := waitForCollectorSamples(t, units, nil)
	a.Name = ids[1]
	apply(&a, call(a))
	a.Name = ids[0]
	apply(&a, call(a))
	b.Op = "access.snapshot"
	if v := call(b); v.Profile != ids[1] {
		t.Fatal("changing company on PC A switched PC B")
	}
	waitForCollectorSamples(t, units, first)
}

func seedCollectorCompanies(t *testing.T, ctx context.Context, store *storage.Store, create func(string)) []string {
	t.Helper()
	ids, devices := make([]string, 2), make([]string, 2)
	for i := range ids {
		ids[i] = uuid.NewString()
		create(ids[i])
		for devices[i] == "" || pulse.Slot(devices[i]) != 0 {
			devices[i] = uuid.NewString()
		}
		if code := store.UpdateEquipment(ctx, ids[i], func(st *equipment.State) equipment.Code {
			st.Devices = []equipment.Device{{ID: devices[i], Name: "Synthetic", Revision: 1, Active: true,
				Address: "127.0.0.1", Port: 22, Transport: equipment.TransportSSH, Role: equipment.RoleConcentrator}}
			return equipment.OK
		}); code != equipment.OK {
			t.Fatalf("seed company %d: %s", i, code)
		}
	}
	return ids
}

func startCollectorPingTest(ctx context.Context, store *storage.Store, profile collectorCompany) companyRounds {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	ping := composePulse(func(run func(context.Context)) {
		go func() { defer close(done); run(ctx) }()
	}, profile, store)
	return companyRounds{ping: ping, cancel: cancel, done: done}
}

func waitForCollectorSamples(t *testing.T, units []*storage.Store, after []int64) []int64 {
	t.Helper()
	deadline := time.Now().Add(13 * time.Second)
	for time.Now().Before(deadline) {
		now := time.Now()
		samples := make([]int64, len(units))
		fresh := true
		for i, unit := range units {
			count, age := unit.CollectorSamplingStatus(context.Background(), now)
			samples[i] = now.Unix() - age
			fresh = fresh && count == 1 && age >= 0 && (after == nil || samples[i] > after[i])
		}
		if fresh {
			return samples
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal("both company stores did not receive fresh samples")
	return nil
}
