package storage

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"maps"
	"testing"

	"github.com/google/uuid"
)

func TestPPPCatalogDeviceDirectoryPreservesLabelsAndCollectionState(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	peer := elsewherePeer(t, j, target)
	ppSynthetic(t, j, target, 2)
	// ignored: Only the final device state is relevant.
	if _, err := j.st.unit.Exec("UPDATE devices SET identity='nome compartilhado',active=CASE WHEN id=? THEN 0 ELSE active END",
		peer.Device.ID); err != nil {
		t.Fatal(err)
	}
	full, code := j.st.ReadEquipment(ctx, companyX)
	if code != equipment.OK {
		t.Fatal(code)
	}
	devices, code := j.st.ReadPPPCatalogDevices(ctx, companyX)
	if code != equipment.OK || len(devices) != len(full.Devices) {
		t.Fatal(code, len(devices), len(full.Devices))
	}
	if !maps.Equal(equipment.DisplayNames(devices), equipment.DisplayNames(full.Devices)) {
		t.Fatal("catalog lost the disambiguated labels")
	}
	for i, actual := range devices {
		expected := full.Devices[i]
		if actual.ID != expected.ID || actual.Role != expected.Role ||
			actual.Active != expected.Active || actual.TrashedAt != expected.TrashedAt {
			t.Fatal("catalog returned a different device or collection state")
		}
		if expected.PPPoE != nil && (actual.PPPoE == nil ||
			actual.PPPoE.Online != expected.PPPoE.Online || actual.PPPoE.Offline != expected.PPPoE.Offline) {
			t.Fatal("catalog returned a different capacity hint")
		}
	}
}

func TestPPPCatalogObservationKeepsCachedRowsIsolatedAndLinksFresh(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	device := target.Device.ID
	if empty, code := j.st.PPPCatalogObservation(ctx, companyX, device, ""); code != equipment.OK || empty != nil {
		t.Fatalf("current observation before the first publication: %s, %v", code, empty)
	}
	observation := ppSynthetic(t, j, target, 1, "cliente-sintetico")
	seedCatalogObservationLink(t, j, observation)
	read := func(id string) equipment.PPRow {
		t.Helper()
		o, code := j.st.PPPCatalogObservation(ctx, companyX, device, id)
		if code != equipment.OK || len(o.Rows) != 1 {
			t.Fatalf("expected one catalog row, got %s", code)
		}
		return o.Rows[0]
	}
	first := read(observation.ID)
	page, code := j.st.PPPage(ctx, companyX, equipment.PPInput{
		DeviceID: device, ObservationID: observation.ID, Query: &equipment.PPQuery{PageSize: 50},
	})
	if code != equipment.OK || len(page.Rows) != 1 {
		t.Fatal("session page", code)
	}
	for _, row := range []equipment.PPRow{first, page.Rows[0]} {
		if row.LinkedDeviceID != device || row.LinkedDeviceName != target.Device.Name {
			t.Fatal("session lost the linked device identity")
		}
	}
	assertCatalogObservationContext(t, first, target.Device.Name)
	*first.Context.VLAN = 99
	if _, err := j.st.unit.Exec(`UPDATE devices SET name='AP sintético atualizado' WHERE id=?`, device); err != nil {
		t.Fatal(err)
	}
	second := read(observation.ID)
	assertCatalogObservationContext(t, second, "AP sintético atualizado")
	next := ppSynthetic(t, j, target, 1, "novo-cliente-sintetico")
	if row := read(next.ID); row.Login != "novo-cliente-sintetico" || row.LinkedAPName != "" {
		t.Fatal("the new observation retained the previous reading")
	}
	if row := read(""); row.Login != "novo-cliente-sintetico" {
		t.Fatal("the current catalog read returned a superseded observation")
	}
	if _, code := j.st.PPPCatalogObservation(ctx, companyX, device, observation.ID); code != equipment.ObservationMissing {
		t.Fatal("the cache served an observation removed from storage", code)
	}
}

func seedCatalogObservationLink(t *testing.T, j *journey, observation *equipment.PPObservation) {
	t.Helper()
	device := observation.DeviceID
	if _, err := j.st.unit.Exec(`UPDATE pppoe_rows SET row_json=json_set(row_json,'$.context',json('{"vlan":17}'))
 WHERE observation_id=?`, observation.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := j.st.unit.Exec(`INSERT INTO radio_links VALUES(?,?,?,json_object('ap_id',?,'cpe_id',?))`,
		device, equipment.PPScope, observation.Rows[0].Login, device, device); err != nil {
		t.Fatal(err)
	}
}

func assertCatalogObservationContext(t *testing.T, row equipment.PPRow, ap string) {
	t.Helper()
	if row.Context == nil || row.Context.VLAN == nil || *row.Context.VLAN != 17 || row.LinkedAPName != ap {
		t.Fatal("the catalog read retained a caller mutation or an obsolete AP name")
	}
}

func TestPPPObservationCacheBoundsRetainedRowsAcrossDevices(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	small := ppSynthetic(t, j, target, 1)
	ref := equipment.PPInput{DeviceID: target.Device.ID, ObservationID: small.ID, ReferenceID: uuid.NewString(), Operation: uuid.NewString()}
	if _, code := j.st.SavePPReference(context.Background(), companyX, ref, "ppref:cache-budget"); code != equipment.OK {
		t.Fatal(code)
	}
	large := ppSynthetic(t, j, target, 2)
	ctx := context.Background()
	cache := &pppReadCache{}
	cache.selectUnit(j.st.unit)

	// Fill most of the budget without publishing thousands of fixture rows to SQLite.
	for remaining, i := pppReadCacheRows-1, 0; remaining > 0; i++ {
		count := min(remaining, equipment.PPMaxRows)
		cache.observations[fmt.Sprint(i)] = catalogObservationRows{rows: make([]equipment.PPRow, count)}
		remaining -= count
	}
	device := target.Device.ID
	read := func(o *equipment.PPObservation, count int) {
		t.Helper()
		meta := &equipment.PPObservation{ID: o.ID, Count: count}
		if rows, code := cache.readObservation(ctx, j.st.unit, device, meta); code != equipment.OK || len(rows) != count {
			t.Fatalf("read: count=%d code=%s", len(rows), code)
		}
	}

	read(small, 1)
	if cached := cache.observations[device]; cached.id != small.ID {
		t.Fatal("read within the remaining row budget was not cached")
	}
	read(large, 2)
	if _, found := cache.observations[device]; found {
		t.Fatal("replacement exceeded the shared row budget")
	}
	read(small, 1)
	if cached := cache.observations[device]; cached.id != small.ID {
		t.Fatal("replacement did not release the old observation's budget")
	}
	cache.selectUnit(nil)
	if len(cache.observations) != 0 {
		t.Fatal("switching databases retained old observations")
	}
}
