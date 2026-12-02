package pppoe

import (
	"context"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

type serverCatalogReadStore struct {
	freshnessStore
	catalog    []equipment.PPPEntry
	groups     []equipment.PPGroup
	groupReads int
	linkReads  int
}

func (s *serverCatalogReadStore) ReadPPPCatalog(context.Context, string, string) ([]equipment.PPPEntry, map[string]string, bool, Code) {
	return s.catalog, nil, false, OK
}

func (s *serverCatalogReadStore) PPContextCounts(_ context.Context, _ string, in PPInput) (PPView, Code) {
	s.groupReads++
	next := min(in.Offset+equipment.PageSize, len(s.groups))
	return PPView{Groups: s.groups[in.Offset:next], More: next < len(s.groups), NextOffset: next}, OK
}

func (s *serverCatalogReadStore) PPContextGroups(context.Context, string, string, *equipment.PPObservation) ([]equipment.PPGroup, Code) {
	s.groupReads++
	return s.groups, OK
}

func (s *serverCatalogReadStore) PPPRadioLinks(context.Context, string, string) ([]equipment.RadioLink, Code) {
	s.linkReads++
	return nil, OK
}

func TestServerCatalogReadsContextGroupsAndRadioLinksOncePerConcentrator(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const device = "00000000-0000-4000-8000-000000000001"
	const vlan, peak = 200, 15
	store := &serverCatalogReadStore{
		freshnessStore: freshnessStore{
			devices: []Device{{ID: device, Identity: "Concentrador", Role: equipment.RoleConcentrator, Active: true}},
			obs:     map[string]*PPObservation{device: freshnessObs(device, "observation", now, 1)},
			rows:    map[string][]PPRow{device: {{ID: "row", Login: "synthetic", State: "ONLINE"}}},
		},
	}
	vlanValue, peakValue := vlan, peak
	for n := 0; n <= equipment.PageSize; n++ {
		store.groups = append(store.groups, equipment.PPGroup{Service: fmt.Sprintf("service-%02d", n), VLAN: &vlanValue, Peak: &peakValue})
	}
	store.catalog = []equipment.PPPEntry{
		{Kind: "vlan", Name: "ether1", DeviceID: device, VLAN: &vlanValue},
		{ID: "first", Kind: "server", DeviceID: device, Service: "service-00", Interface: "ether1"},
		{ID: "last", Kind: "server", DeviceID: device, Service: fmt.Sprintf("service-%02d", equipment.PageSize), Interface: "ether1"},
	}
	service := New(inventory.New(ppReviewAuth{}, store, admissionVault{}, nil, &admissionIDs{}, func() time.Time { return now }), nil)
	input := PPInput{DeviceID: device, PPPQuery: &equipment.PPPQuery{Screen: "servers"}}
	var got PPView
	if code := service.handlePPPList(context.Background(), Command{}, input, &got); code != OK {
		t.Fatalf("listing servers: %s", code)
	}
	if len(got.Entries) != 2 || got.Entries[1].ID != "last" || got.Entries[1].Peak == nil || *got.Entries[1].Peak != peak {
		t.Fatalf("peak from the last group is missing: %+v", got.Entries)
	}
	if store.groupReads != 1 || store.linkReads != 1 {
		t.Fatalf("one read per concentrator required, got %d group reads and %d radio-link reads", store.groupReads, store.linkReads)
	}
}
