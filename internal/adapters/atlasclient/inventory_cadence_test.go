package atlasclient

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
)

func TestInventoryCadenceIgnoresReadTimestamps(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	env := newTestEnv(t, clock)
	ctx := context.Background()
	const invite = "atlasci_inventory_fixture"
	env.server.AddInvite(invite, "Provedor de teste")
	st, code := env.svc.Link(ctx, env.compA, env.server.URL(), invite)
	if code != equipment.OK {
		t.Fatal(code)
	}
	db := openCompanyDBForTest(t, env)
	seedScaleCompanyDB(t, db, env.compA, now, 1, 0)
	publish := func() {
		before := env.store.EquipmentModSeq(env.compA)
		code := env.store.UpdateEquipment(ctx, env.compA, func(state *equipment.State) equipment.Code {
			d := &state.Devices[0]
			d.Result = &equipment.Observation{At: now.Format(time.RFC3339)}
			return equipment.OK
		})
		if code != equipment.OK || env.store.EquipmentModSeq(env.compA) <= before {
			t.Fatalf("equipment observation commit must advance mod seq, code %s", code)
		}
	}
	publish()
	w := NewWorker(WorkerConfig{Company: env.compA, Store: env.store, Vault: env.vault, Client: env.svc.Client, Now: clock})
	w.Step(ctx)
	assertInventoryNulls(t, env.server.SyncsFor(st.KeyID)[0].Payload.InventorySnapshot)
	for i := 1; i <= 30; i++ {
		now = now.Add(20 * time.Second)
		publish()
		w.Step(ctx)
		if i == 6 {
			t.Logf("inventories in first 2 minutes after initial sync: %d", countInventoryCalls(env, st.KeyID)-1)
		}
	}
	if got := countInventoryCalls(env, st.KeyID) - 1; got != 0 {
		t.Fatalf("sent %d inventories after 30 timestamp-only reads in 10 minutes, want 0", got)
	}
	now = now.Add(10 * time.Second)
	// ignored: Only the SQL error is needed for the persisted rename fixture.
	if _, err := db.Exec(`UPDATE devices SET name='Concentrador renomeado' WHERE id='dev_000'`); err != nil {
		t.Fatal(err)
	}
	w.Step(ctx)
	if got := countInventoryCalls(env, st.KeyID); got != 2 {
		t.Fatalf("rename must send one inventory at the next sync, got %d total", got)
	}
	now = now.Add(time.Hour)
	publish()
	w.Step(ctx)
	calls := env.server.SyncsFor(st.KeyID)
	last := calls[len(calls)-1].Payload.InventorySnapshot
	if countInventoryCalls(env, st.KeyID) != 3 || last == nil || len(last.Equipment) != 1 ||
		last.Equipment[0].LastReadAt == nil || *last.Equipment[0].LastReadAt != now.Format(time.RFC3339) {
		t.Fatalf("hourly sync must send updated last_read_at, got %+v", last)
	}
	env.server.EnqueueRequest(st.KeyID, atlassync.SyncRequest{Type: "FULL_INVENTORY"})
	w.Step(ctx)
	w.Step(ctx)
	if got := countInventoryCalls(env, st.KeyID); got != 4 {
		t.Fatalf("FULL_INVENTORY must force one inventory, got %d total", got)
	}
}

func countInventoryCalls(env *testEnv, key string) int {
	count := 0
	for _, call := range env.server.SyncsFor(key) {
		if call.Payload.InventorySnapshot != nil {
			count++
		}
	}
	return count
}

func assertInventoryNulls(t *testing.T, snapshot *atlassync.InventorySnapshot) {
	t.Helper()
	if snapshot == nil || len(snapshot.Equipment) != 1 {
		t.Fatalf("expected one equipment item, got %+v", snapshot)
	}
	body, err := json.Marshal(snapshot.Equipment[0])
	if err != nil || !bytes.Contains(body, []byte(`"vendor":null`)) ||
		!bytes.Contains(body, []byte(`"firmware":null`)) || !bytes.Contains(body, []byte(`"model":null`)) {
		t.Fatalf("nullable inventory values must reach the contract server, body=%s err=%v", body, err)
	}
}
