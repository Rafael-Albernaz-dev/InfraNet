package pppoe

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"testing"
	"time"
)

func TestSessionShowsDisabledRegistrationWithoutTunnel(t *testing.T) {
	disabled := true
	rows := []PPRow{{Login: "fixture"}}
	entry := equipment.PPPEntry{Kind: "secret", Service: "pppoe", Name: "fixture",
		Client: "Cliente A", Profile: "Plano A", Disabled: &disabled}
	applyCatalogProfiles(rows, []equipment.PPPEntry{entry})
	if rows[0].Client != "Cliente A" || rows[0].CatalogProfile != "Plano A" {
		t.Fatalf("missing disabled registration: %+v", rows[0])
	}
}

func TestSessionDistinguishesMissingAndConflictingCatalogEntries(t *testing.T) {
	disabled := true
	entries := []equipment.PPPEntry{
		{Name: "both", Kind: "secret", Service: "any", Profile: "plan-a", Disabled: &disabled},
		{Name: "both", Kind: "secret", Service: "pppoe", Profile: "plan-b", Disabled: &disabled},
	}
	rows := []PPRow{{Login: "both"}, {Login: "missing"}, {Login: "known", Context: &PPContext{SecretState: "active"}}}
	applyCatalogProfiles(rows, entries)
	if !rows[0].CatalogAmbiguous || rows[0].CatalogMissing || rows[0].CatalogProfile != "" ||
		!rows[1].CatalogMissing || rows[2].CatalogMissing {
		t.Fatalf("incorrect reference: %+v", rows)
	}
}

func TestOneEnabledRegistrationWinsOverDisabledCopies(t *testing.T) {
	on, off := false, true
	entries := []equipment.PPPEntry{
		{Name: "fixture", Kind: "secret", Service: "pppoe", Client: "A", Profile: "plan-a", Disabled: &on},
		{Name: "fixture", Kind: "secret", Service: "any", Client: "B", Profile: "plan-b", Disabled: &off},
	}
	rows := []PPRow{{Login: "fixture"}}
	applyCatalogProfiles(rows, entries)
	if rows[0].Client != "A" || rows[0].CatalogProfile != "plan-a" || rows[0].CatalogAmbiguous {
		t.Fatalf("unexpected match: %+v", rows)
	}
}

type emptyCatalogStore struct {
	freshnessStore
	dates   map[string]string
	limited bool
}

func (s *emptyCatalogStore) ReadPPPCatalog(context.Context, string, string) ([]equipment.PPPEntry, map[string]string, bool, Code) {
	return nil, s.dates, s.limited, OK
}

func TestEmptyCatalogRequiresACompleteReadOfTheSameConcentrator(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	d := Device{ID: "00000000-0000-4000-8000-000000000001", Identity: "fixture", Role: equipment.RoleConcentrator, Active: true}
	store := &emptyCatalogStore{freshnessStore: freshnessStore{
		devices: []Device{d}, obs: map[string]*PPObservation{d.ID: freshnessObs(d.ID, "o1", now, 1)},
		rows: map[string][]PPRow{d.ID: {{ID: "r", Login: "fixture", State: "ONLINE"}}},
	}, dates: map[string]string{"another": PPTime(now)}}
	svc := New(inventory.New(ppReviewAuth{}, store, admissionVault{}, nil, &admissionIDs{}, func() time.Time { return now }), nil)
	for _, tc := range []struct{ read, limited, wantMissing bool }{{false, false, false}, {true, true, false}, {true, false, true}} {
		if tc.read {
			store.dates[d.ID] = PPTime(now)
		}
		store.limited = tc.limited
		entries, code := svc.pppSnapshot(context.Background(), "p", PPInput{PPPQuery: &equipment.PPPQuery{Screen: "sessions"}}, &PPView{})
		if code != OK || len(entries) != 1 || entries[0].Session == nil || entries[0].Session.CatalogMissing != tc.wantMissing {
			t.Fatalf("catalog state %+v: code=%s entries=%+v", tc, code, entries)
		}
	}
}
