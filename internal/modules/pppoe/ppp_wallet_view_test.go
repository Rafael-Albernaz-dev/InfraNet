package pppoe

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"testing"
	"time"
)

type walletViewStore struct {
	freshnessStore
	catalog  []equipment.PPPEntry
	removals []equipment.PPPEntry
}

func (s *walletViewStore) ReadPPPCatalog(context.Context, string, string) ([]equipment.PPPEntry, map[string]string, bool, Code) {
	out := make([]equipment.PPPEntry, len(s.catalog))
	copy(out, s.catalog)
	return out, map[string]string{}, false, OK
}

func (s *walletViewStore) ReadPPPRemovals(context.Context, string, string) ([]equipment.PPPEntry, Code) {
	out := make([]equipment.PPPEntry, len(s.removals))
	copy(out, s.removals)
	return out, OK
}

func buildWalletViewFixture(now time.Time) (*Service, Device) {
	c1 := Device{ID: "00000000-0000-4000-8000-000000000001", Identity: "CCR-CENTRO", Role: equipment.RoleConcentrator, Active: true}
	disabled := true
	store := &walletViewStore{
		freshnessStore: freshnessStore{
			devices: []Device{c1},
			obs:     map[string]*PPObservation{c1.ID: freshnessObs(c1.ID, "o1", now.Add(-15*time.Second), 3)},
			rows: map[string][]PPRow{
				c1.ID: {
					{ID: "r1", Login: "ana", Address: "10.24.0.9", State: "ONLINE"},
					{ID: "r2", Login: "bia", Address: "100.66.4.130", State: "ONLINE"},
					{ID: "r3", Login: "carla", Address: "100.66.4.131", State: "OFFLINE", AbsentEnd: PPTime(now.Add(-48 * time.Hour))},
				},
			},
		},
		catalog: []equipment.PPPEntry{
			{ID: "*p1", Kind: "pool", DeviceID: c1.ID, Name: "bloqueados", Ranges: "10.24.0.0/22"},
			{ID: "*s1", Kind: "secret", DeviceID: c1.ID, Name: "ana", Profile: "Plano-100M", Disabled: &disabled},
			{ID: "*s2", Kind: "secret", DeviceID: c1.ID, Name: "bia", Profile: "Plano-100M", Disabled: &disabled},
			{ID: "*s3", Kind: "secret", DeviceID: c1.ID, Name: "carla", Profile: "SGP-BLOQUEADOS", Disabled: &disabled},
			{ID: "*s4", Kind: "secret", DeviceID: c1.ID, Name: "duda", Profile: "Plano-50M", Disabled: &disabled},
		},
		removals: []equipment.PPPEntry{
			{ID: "*s9", Kind: "secret", DeviceID: c1.ID, Name: "eva", Profile: "Plano-50M", State: "REMOVED", At: PPTime(now.Add(-2 * time.Hour))},
		},
	}
	inv := inventory.New(ppReviewAuth{}, store, admissionVault{}, nil, &admissionIDs{}, func() time.Time { return now })
	return New(inv, nil), c1
}

func TestPPPListMarksBlockedAndFiltersWalletScreens(t *testing.T) {
	now := time.Date(2026, 11, 19, 14, 10, 0, 0, time.UTC)
	svc, _ := buildWalletViewFixture(now)
	q := Command{}
	q.Scope.Profile = "p"

	var sess PPView
	if code := svc.handlePPPList(context.Background(), q, PPInput{
		PPPQuery: &equipment.PPPQuery{Screen: "sessions", Filters: map[string]string{"state": "Bloqueado"}},
	}, &sess); code != OK {
		t.Fatal(code)
	}
	if sess.Counts["ONLINE"] != 2 || sess.Counts["OFFLINE"] != 1 || sess.Counts["BLOCKED"] != 1 || len(sess.Entries) != 2 {
		t.Fatalf("unexpected blocked sessions: counts=%+v entries=%+v", sess.Counts, sess.Entries)
	}

	var secrets PPView
	if code := svc.handlePPPList(context.Background(), q, PPInput{
		PPPQuery: &equipment.PPPQuery{Screen: "secrets", Filters: map[string]string{"state": "Sem sessão vista"}},
	}, &secrets); code != OK {
		t.Fatal(code)
	}
	if len(secrets.Entries) != 1 || secrets.Entries[0].Name != "duda" || secrets.Entries[0].State != "" {
		t.Fatalf("expected duda with empty State, got %+v", secrets.Entries)
	}
	if secrets.Counts["TOTAL"] != 4 || secrets.Counts["BLOCKED"] != 2 || secrets.Counts["BLOCKED_SECRETS"] != 1 {
		t.Fatalf("unexpected secret counts: %+v", secrets.Counts)
	}
	if secrets.Counts["REMOVED"] != 1 || secrets.Counts["POOLS"] != 1 {
		t.Fatalf("unexpected removal/pool counts: %+v", secrets.Counts)
	}
}

func TestPPPListShowsRemovedAndHidesPoolsFromAllScreens(t *testing.T) {
	now := time.Date(2026, 11, 19, 14, 10, 0, 0, time.UTC)
	svc, _ := buildWalletViewFixture(now)
	q := Command{}
	q.Scope.Profile = "p"

	var removed PPView
	if code := svc.handlePPPList(context.Background(), q, PPInput{
		PPPQuery: &equipment.PPPQuery{Screen: "removed"},
	}, &removed); code != OK || len(removed.Entries) != 1 || removed.Entries[0].Name != "eva" {
		t.Fatalf("expected removed eva, got %s %+v", code, removed.Entries)
	}

	for _, screen := range []string{"sessions", "servers", "secrets", "profiles", "l2tp", "removed"} {
		var view PPView
		if code := svc.handlePPPList(context.Background(), q, PPInput{
			PPPQuery: &equipment.PPPQuery{Screen: screen},
		}, &view); code != OK {
			t.Fatal(screen, code)
		}
		for _, e := range view.Entries {
			if e.Kind == "pool" {
				t.Fatalf("pool leaked into screen %s: %+v", screen, e)
			}
		}
	}
}

func TestPPPSummaryCountsWalletBlockedAndNeverSeenExcludingRemoved(t *testing.T) {
	now := time.Date(2026, 11, 19, 14, 10, 0, 0, time.UTC)
	svc, c1 := buildWalletViewFixture(now)
	q := Command{}
	q.Scope.Profile = "p"
	var view PPView
	if code := svc.handlePPPSummary(context.Background(), q, PPInput{DeviceID: c1.ID}, &view); code != OK || view.Summary == nil {
		t.Fatalf("summary failed: %s %+v", code, view.Summary)
	}
	got := *view.Summary
	if got.Wallet != 4 || got.Online != 2 || got.Offline != 1 || got.NeverSeen != 1 || got.Blocked != 2 {
		t.Fatalf("unexpected summary: %+v", got)
	}
}
