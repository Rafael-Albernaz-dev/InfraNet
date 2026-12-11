package pppoe

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"testing"
	"time"
)

type freshnessStore struct {
	ppReviewStore
	devices []Device
	obs     map[string]*PPObservation
	rows    map[string][]PPRow
}

func (s *freshnessStore) ReadEquipment(context.Context, string) (equipment.State, Code) {
	return equipment.State{Devices: s.devices}, OK
}
func (s *freshnessStore) ReadPPPCatalog(context.Context, string, string) ([]equipment.PPPEntry, map[string]string, bool, Code) {
	return nil, map[string]string{}, false, OK
}
func (s *freshnessStore) ReadPPPRemovals(context.Context, string, string) ([]equipment.PPPEntry, Code) {
	return nil, OK
}
func (s *freshnessStore) SavePPPCatalog(context.Context, string, Device, uint64, *PPReadResult) Code {
	return OK
}
func (s *freshnessStore) PPPRadioLinks(context.Context, string, string) ([]equipment.RadioLink, Code) {
	return nil, OK
}
func (s *freshnessStore) PPPDropsToday(context.Context, string, string, string) (int, Code) {
	return 0, OK
}
func (s *freshnessStore) PPCurrent(_ context.Context, _, deviceID string) (PPView, Code) {
	return PPView{Current: s.obs[deviceID]}, OK
}
func (s *freshnessStore) PPObservation(_ context.Context, _, deviceID, _ string) (*PPObservation, Code) {
	copyObs := *s.obs[deviceID]
	copyObs.Rows = nil
	return &copyObs, OK
}
func (s *freshnessStore) PPPCatalogObservation(_ context.Context, _, deviceID, _ string) (*PPObservation, Code) {
	if s.obs[deviceID] == nil {
		return nil, OK
	}
	o := *s.obs[deviceID]
	o.Rows = append([]PPRow(nil), s.rows[deviceID]...)
	return &o, OK
}
func (s *freshnessStore) PPPage(_ context.Context, _ string, in PPInput) (PPView, Code) {
	return PPView{Rows: s.rows[in.DeviceID]}, OK
}
func (s *freshnessStore) PPContextGroups(context.Context, string, string, *equipment.PPObservation) ([]equipment.PPGroup, Code) {
	return nil, OK
}

func (s *freshnessStore) PPContextCounts(context.Context, string, PPInput) (PPView, Code) {
	return PPView{}, OK
}

func freshnessObs(deviceID, obsID string, ended time.Time, count int) *PPObservation {
	return &PPObservation{
		ID:         obsID,
		DeviceID:   deviceID,
		Count:      count,
		Provenance: PPProvenance{Ended: PPTime(ended)},
	}
}

func TestPPPSessionsExcludeStaleConcentratorAndKeepFreshOnes(t *testing.T) {
	now := time.Date(2026, 11, 19, 14, 10, 0, 0, time.UTC)
	c1 := Device{ID: "00000000-0000-4000-8000-000000000001", Identity: "CCR-CENTRO", Role: equipment.RoleConcentrator, Active: true}
	c2 := Device{ID: "00000000-0000-4000-8000-000000000002", Identity: "CCR-NORTE", Role: equipment.RoleConcentrator, Active: true}
	store := &freshnessStore{
		devices: []Device{c1, c2},
		obs: map[string]*PPObservation{
			c1.ID: freshnessObs(c1.ID, "o1", now.Add(-30*time.Second), 1),
			c2.ID: freshnessObs(c2.ID, "o2", now.Add(-3*time.Minute), 1),
		},
		rows: map[string][]PPRow{
			c1.ID: {{ID: "row-ana", Login: "ana", State: "ONLINE"}},
			c2.ID: {{ID: "row-bia", Login: "bia", State: "ONLINE"}},
		},
	}
	inv := inventory.New(ppReviewAuth{}, store, admissionVault{}, nil, &admissionIDs{}, func() time.Time { return now })
	svc := New(inv, nil)
	q := Command{}
	q.Scope.Profile = "p"
	var v PPView
	code := svc.handlePPPList(context.Background(), q, PPInput{PPPQuery: &equipment.PPPQuery{Screen: "sessions"}}, &v)
	if code != OK {
		t.Fatalf("code = %s", code)
	}
	if len(v.Entries) != 1 || v.Entries[0].Name != "ana" {
		t.Fatalf("stale concentrator leaked into sessions: %+v", v.Entries)
	}
	if v.Counts["ONLINE"] != 1 || v.Counts["OFFLINE"] != 0 {
		t.Fatalf("counts included stale concentrator: %+v", v.Counts)
	}
	if len(v.Sources) != 2 || !v.Sources[0].Fresh || v.Sources[1].Fresh || v.Sources[1].Name != "CCR-NORTE" {
		t.Fatalf("unexpected sources: %+v", v.Sources)
	}
}

func TestPPPSessionsWithNoFreshSourcesReturnsEmptyWithoutCounts(t *testing.T) {
	now := time.Date(2026, 11, 19, 14, 10, 0, 0, time.UTC)
	c1 := Device{ID: "00000000-0000-4000-8000-000000000001", Identity: "CCR-CENTRO", Role: equipment.RoleConcentrator, Active: true}
	store := &freshnessStore{
		devices: []Device{c1},
		obs: map[string]*PPObservation{
			c1.ID: freshnessObs(c1.ID, "o1", now.Add(-5*time.Minute), 1),
		},
		rows: map[string][]PPRow{
			c1.ID: {{ID: "row-ana", Login: "ana", State: "ONLINE"}},
		},
	}
	inv := inventory.New(ppReviewAuth{}, store, admissionVault{}, nil, &admissionIDs{}, func() time.Time { return now })
	svc := New(inv, nil)
	q := Command{}
	q.Scope.Profile = "p"
	var v PPView
	code := svc.handlePPPList(context.Background(), q, PPInput{PPPQuery: &equipment.PPPQuery{Screen: "sessions"}}, &v)
	if code != OK {
		t.Fatalf("code = %s", code)
	}
	if len(v.Entries) != 0 || v.Total != 0 || v.Counts != nil {
		t.Fatalf("expected empty sessions and nil counts without fresh source, got entries=%d total=%d counts=%+v",
			len(v.Entries), v.Total, v.Counts)
	}
	if len(v.Sources) != 1 || v.Sources[0].Fresh || v.Sources[0].ReadAt == "" {
		t.Fatalf("expected stale source metadata, got %+v", v.Sources)
	}
}
