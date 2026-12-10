package ipc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestAtlasPreviewContractStrictWhitelistAndEnums(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	src := syntheticAtlasSource()
	preview, err := BuildAtlasPreview(now, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Payloads) != 1 {
		t.Fatalf("expected 1 payload, got %d", len(preview.Payloads))
	}
	raw, err := json.Marshal(preview.Payloads[0])
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	assertNoForbiddenKeys(t, doc, "")
	assertTopLevelContract(t, doc)
	assertEventIDMatchesSHA256(t, preview.Payloads[0].Events[0])
	if preview.Summary.OpenBytes != len(raw) || preview.Summary.GzipBytes <= 0 {
		t.Fatalf("unexpected byte metrics: open=%d actual=%d gzip=%d",
			preview.Summary.OpenBytes, len(raw), preview.Summary.GzipBytes)
	}
}

func syntheticAtlasSource() atlassync.SourceData {
	return atlassync.SourceData{
		Devices: []atlassync.DeviceRecord{
			{
				Device: equipment.Device{
					ID: "dev_conc", Name: "Conc-01", Address: "192.0.2.1", Port: 22, Active: true,
					Role: equipment.RoleConcentrator, GroupID: "grp_root", Note: "segredo local",
					Fingerprint: "SHA256:abc", Result: &equipment.Observation{
						Family: "mikrotik", Board: "CCR2116", Version: "7.14.3", At: "2026-12-02T14:58:00Z",
					},
				},
				BaseRole: equipment.RoleConcentrator, PresenceState: "ONLINE",
			},
			{
				Device: equipment.Device{
					ID: "dev_ap", Name: "AP-Norte", Address: "192.0.2.2", Port: 22, Active: true,
					Role: equipment.RoleAP, GroupID: "grp_child",
				},
				BaseRole: equipment.RoleAP, PresenceState: "ONLINE", WirelessMAC: "02:AA:BB:CC:DD:EE", Manufacturer: "MikroTik",
			},
			{
				Device: equipment.Device{
					ID: "dev_cpe", Name: "CPE-Cliente", Address: "192.0.2.3", Port: 22, Active: true,
					Role: equipment.RoleCPE, GroupID: "grp_child",
				},
				BaseRole: equipment.RoleCPE, PresenceState: "ONLINE",
			},
		},
		Groups: []equipment.Group{
			{ID: "grp_root", Name: "Matriz"},
			{ID: "grp_child", Parent: "grp_root", Name: "Torre Norte"},
		},
		ConcentratorSessions: []atlassync.ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc", ObservedAt: "2026-12-02T14:59:30Z",
			Rows: []equipment.PPRow{{
				Login: "cliente.exemplo", Address: "198.51.100.10", Caller: "AA:BB:CC:DD:EE:01",
				State: "ONLINE", Uptime: equipment.PPInterval{Known: true, Min: int64(time.Hour)},
			}},
		}},
		RadioLinks: []equipment.RadioLink{{
			Concentrator: "dev_conc", Login: "cliente.exemplo", AP: "dev_ap", CPE: "dev_cpe", MAC: "02:00:00:00:00:01",
		}},
		APReadings: []equipment.RadioReading{{
			DeviceID: "dev_ap", Perspective: "AP", At: "2026-12-02T14:59:10Z",
			Clients: []equipment.RadioClient{{
				MAC:     "02:00:00:00:00:01",
				Metrics: []equipment.RadioMetric{{Name: "signal", Value: -61, Unit: "dBm", At: "2026-12-02T14:59:10Z"}},
			}},
		}},
		InterfaceAPs: []equipment.InterfaceAPs{{Concentrator: "dev_conc", APs: []string{"dev_ap"}}},
		Events: []equipment.EventRow{{
			DeviceID: "dev_conc", Kind: "PPP_SESSION", Subject: "cliente.exemplo",
			Started: "2026-12-02T14:00:00Z", Ended: "2026-12-02T14:05:00Z", Reason: "peer not responding",
		}},
	}
}

func assertNoForbiddenKeys(t *testing.T, v any, path string) {
	t.Helper()
	forbidden := map[string]bool{}
	for _, k := range atlassync.ForbiddenKeys() {
		forbidden[k] = true
	}
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			if forbidden[k] {
				t.Fatalf("forbidden key %q found at %s", k, path)
			}
			assertNoForbiddenKeys(t, val, path+"."+k)
		}
	case []any:
		for _, item := range node {
			assertNoForbiddenKeys(t, item, path+"[]")
		}
	}
}

func assertKeysAllowed(t *testing.T, obj map[string]any, allowed []string, label string) {
	t.Helper()
	set := make(map[string]bool, len(allowed))
	for _, k := range allowed {
		set[k] = true
	}
	for k := range obj {
		if !set[k] {
			t.Fatalf("%s has key %q outside contract whitelist", label, k)
		}
	}
}

func assertEnum(t *testing.T, val any, allowed []string, label string) {
	t.Helper()
	s, ok := val.(string)
	if !ok {
		t.Fatalf("%s is not a string: %T", label, val)
	}
	for _, a := range allowed {
		if s == a {
			return
		}
	}
	t.Fatalf("%s value %q not in contract enum %v", label, s, allowed)
}

func assertTopLevelContract(t *testing.T, doc map[string]any) {
	t.Helper()
	assertKeysAllowed(t, doc, []string{
		"contract_version", "sequence", "sent_at",
		"sessions_snapshot", "inventory_snapshot", "session_changes", "events", "live_read_results",
	}, "sync")
	if doc["contract_version"] != atlassync.ContractVersion {
		t.Fatalf("unexpected contract_version: %v", doc["contract_version"])
	}
	assertSessionsContract(t, doc["sessions_snapshot"].(map[string]any))
	assertInventoryContract(t, doc["inventory_snapshot"].(map[string]any))
	assertEventsContract(t, doc["events"].([]any))
}

func assertSessionsContract(t *testing.T, snap map[string]any) {
	t.Helper()
	assertKeysAllowed(t, snap, []string{"snapshot_id", "observed_at", "part", "parts", "items"}, "sessions_snapshot")
	for _, raw := range snap["items"].([]any) {
		item := raw.(map[string]any)
		assertKeysAllowed(t, item, []string{
			"login", "concentrator_id", "ip_address", "caller_id", "cpe_mac", "ap_id",
			"state", "state_origin", "since", "observed_at", "signal",
		}, "session")
		assertEnum(t, item["state"], []string{"ONLINE", "OFFLINE", "BLOQUEADO", "DESCONHECIDO"}, "session.state")
		assertEnum(t, item["state_origin"], []string{"MEDIDO", "INFERIDO", "IMPORTADO", "MANUAL", "DESCONHECIDO"}, "session.state_origin")
		sig := item["signal"].(map[string]any)
		assertKeysAllowed(t, sig, []string{"medium", "dbm", "cpe_dbm", "origin", "observed_at"}, "session.signal")
		assertEnum(t, sig["medium"], []string{"RADIO", "FIBRA"}, "signal.medium")
		assertEnum(t, sig["origin"], []string{"MEDIDO", "INFERIDO", "IMPORTADO", "MANUAL", "DESCONHECIDO"}, "signal.origin")
	}
}

func assertInventoryContract(t *testing.T, inv map[string]any) {
	t.Helper()
	assertKeysAllowed(t, inv, []string{"snapshot_id", "observed_at", "part", "parts", "equipment", "groups", "links"}, "inventory_snapshot")
	for _, raw := range inv["equipment"].([]any) {
		eq := raw.(map[string]any)
		assertKeysAllowed(t, eq, []string{
			"id", "name", "kind", "vendor", "model", "firmware", "group_id",
			"management_address", "state", "maintenance_until", "last_read_at",
		}, "equipment")
		assertEnum(t, eq["kind"], []string{
			"CONCENTRADOR", "AP", "CPE", "PTP", "OLT", "SWITCH", "ROTEADOR", "OUTRO", "DESCONHECIDO",
		}, "equipment.kind")
		assertEnum(t, eq["state"], []string{"ONLINE", "OFFLINE", "DESCONHECIDO"}, "equipment.state")
	}
	for _, raw := range inv["groups"].([]any) {
		assertKeysAllowed(t, raw.(map[string]any), []string{"id", "parent_id", "name"}, "group")
	}
	for _, raw := range inv["links"].([]any) {
		link := raw.(map[string]any)
		assertKeysAllowed(t, link, []string{"child_id", "parent_id", "origin"}, "link")
		assertEnum(t, link["origin"], []string{"MEDIDO", "INFERIDO", "IMPORTADO", "MANUAL", "DESCONHECIDO"}, "link.origin")
	}
}

func assertEventsContract(t *testing.T, events []any) {
	t.Helper()
	allowedKinds := []string{
		"PPP_SESSION", "OFFLINE", "ONLINE", "REBOOT", "WIRELESS_DROP",
		"AP_CLIENTS_LOST", "FIRMWARE", "REPLACED", "COLLECTION_GAP",
	}
	for _, raw := range events {
		ev := raw.(map[string]any)
		assertKeysAllowed(t, ev, []string{
			"event_id", "device_id", "kind", "subject", "started_at", "ended_at", "reason", "before", "after",
		}, "event")
		assertEnum(t, ev["kind"], allowedKinds, "event.kind")
	}
}

func assertEventIDMatchesSHA256(t *testing.T, ev atlassync.EventItem) {
	t.Helper()
	sum := sha256.Sum256([]byte(ev.DeviceID + "|" + string(ev.Kind) + "|" + ev.Subject + "|" + ev.StartedAt))
	want := hex.EncodeToString(sum[:])
	if ev.EventID != want {
		t.Fatalf("event_id mismatch: got %s want %s", ev.EventID, want)
	}
}

func TestInspectAtlasPreviewIPCAndRelayAllowance(t *testing.T) {
	if !relayInspectorRead(Request{Op: "inspect.atlas-preview"}) {
		t.Fatal("relayInspectorRead must allow inspect.atlas-preview")
	}
	ctx := context.Background()
	runtimeDir, sessionDir := startIPCAtlasTestDaemon(t, ctx)
	client := NewInspectClient(runtimeDir, sessionDir, "", uint32(os.Getuid()))
	if code := client.Login(ctx, "atlas-test-password"); code != foundation.OK {
		t.Fatal(code)
	}
	preview, code := client.AtlasPreview(ctx)
	if code != foundation.OK || preview == nil {
		t.Fatalf("expected OK atlas preview, got code=%s", code)
	}
	if preview.Summary.Sessions != 1 || preview.Summary.Equipment != 3 || preview.Summary.Events != 1 {
		t.Fatalf("unexpected preview summary: %+v", preview.Summary)
	}
}

func startIPCAtlasTestDaemon(t *testing.T, ctx context.Context) (string, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	runtimeDir := filepath.Join(root, "runtime")
	stateDir := filepath.Join(root, "state")
	sessionDir := filepath.Join(root, "xdg")
	for _, d := range []string{runtimeDir, stateDir, sessionDir} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	account := access.New(store, security.Crypto{}, time.Now, uid, "activation", store)
	srv, err := ListenAccess(runtimeDir, uid, account, foundation.Status{Instance: "atlas-ipc"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	attachTestAtlasHooks(srv, store)
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(runCtx) }()
	t.Cleanup(func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	seedTestAtlasCompany(t, ctx, runtimeDir, filepath.Join(root, "client"), uid, "atlas-test-password")
	return runtimeDir, sessionDir
}

func attachTestAtlasHooks(srv *Server, store *storage.Store) {
	AttachInspect(srv, InspectHooks{
		AccountName: func(ctx context.Context) string {
			st, code := store.Read(ctx)
			if code == access.OK && st.Account != nil {
				return st.Account.Name
			}
			return ""
		},
		ActiveCompany: func(ctx context.Context) (string, string) {
			st, code := store.Read(ctx)
			if code == access.OK && st.Account != nil {
				return st.Account.Profile, "Empresa Teste"
			}
			return "", ""
		},
		AtlasPreview: func(context.Context, string) (*InspectAtlasPreview, equipment.Code) {
			p, err := BuildAtlasPreview(time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC), syntheticAtlasSource())
			if err != nil {
				return nil, equipment.Unavailable
			}
			return p, equipment.OK
		},
	})
}

func seedTestAtlasCompany(t *testing.T, ctx context.Context, runtimeDir, clientDir string, uid uint32, password string) {
	t.Helper()
	ui := NewAccountClient(runtimeDir, clientDir, uid)
	if r := ui.Call(ctx, Request{Op: "access.register", Name: "tech", Password: password}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	if r := ui.Call(ctx, Request{Op: "access.login", Name: "tech", Password: password}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	created := ui.Call(ctx, Request{Op: "company.create", Name: "Empresa Teste"})
	if created.Code != foundation.OK || len(created.Data.Companies) == 0 {
		t.Fatal(created.Code)
	}
	if r := ui.Call(ctx, Request{Op: "company.select", Name: created.Data.Companies[0].ID}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
}
