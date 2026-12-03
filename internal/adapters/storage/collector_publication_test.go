package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"infradesktop/internal/modules/access"
)

func TestCollectorPublicationFailureLeavesDestinationEmptyAndAllowsRetry(t *testing.T) {
	ctx := context.Background()
	source := newJourneyWithCompany(t)
	provider := collectorTestVault(0x32)
	snapshot, err := source.st.CollectorCompanySnapshot(ctx, provider, source.q.Profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := snapshot.Close(); err != nil {
			t.Error(err)
		}
	})
	root := privateDir(t)
	target := openPublicationTestCollector(t, root)
	defer func() {
		if target != nil {
			if err := target.Close(); err != nil {
				t.Error(err)
			}
		}
	}()
	machine := access.Machine{ID: "fixture", Name: "fixture"}
	stage := stageCollectorTest(t, root, snapshot)
	err = target.PromoteCollector(ctx, stage, provider, snapshot.Keys, machine, func() error {
		return syscall.ENOSPC
	})
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("publication failure did not reach caller: %v", err)
	}
	assertCollectorUnpublished(t, target, root)
	if err := target.Close(); err != nil {
		t.Fatal(err)
	}
	target = nil
	target = openPublicationTestCollector(t, root)
	assertCollectorUnpublished(t, target, root)
	verifyCollectorMigration(t, root, snapshot, target, machine, provider)
	state, code := target.Read(ctx)
	if code != access.OK || len(state.Companies) != 1 || state.Companies[0].ID != source.q.Profile {
		t.Fatal("retry did not publish exactly the selected company")
	}
	if state, code := source.st.Read(ctx); code != access.OK || state.Account == nil || state.Account.Profile != source.q.Profile {
		t.Fatal("publication failure or retry changed the source")
	}
}

func openPublicationTestCollector(t *testing.T, root string) *Store {
	t.Helper()
	store, err := OpenCollector(root)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func assertCollectorUnpublished(t *testing.T, target *Store, root string) {
	t.Helper()
	if !target.CollectorEmpty(context.Background()) {
		t.Fatal("failed publication changed the destination")
	}
	if _, err := os.Lstat(filepath.Join(root, collectorStatePointer)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed publication left a state pointer: %v", err)
	}
}
