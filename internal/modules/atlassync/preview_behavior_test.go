package atlassync

import (
	"fmt"
	"infradesktop/internal/modules/equipment"
	"testing"
	"time"
)

func testHasher(s string) string {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return fmt.Sprintf("%016x%016x%016x%016x", h, h^0x5a5a5a5a, h^0xa5a5a5a5, uint64(len(s)))
}

func TestSessionWithRadioLinkUsesAPMACAndMeasuredSignal(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	data := SourceData{
		ConcentratorSessions: []ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc_1",
			ObservedAt:     "2026-12-02T14:59:30Z",
			Rows: []equipment.PPRow{{
				Login:   "cliente.radio",
				Address: "198.51.100.10",
				Caller:  "AA:BB:CC:DD:EE:FF",
				State:   "ONLINE",
				Uptime:  equipment.PPInterval{Known: true, Min: int64(2 * time.Hour)},
			}},
		}},
		RadioLinks: []equipment.RadioLink{{
			Concentrator: "dev_conc_1",
			Login:        "cliente.radio",
			AP:           "dev_ap_1",
			CPE:          "dev_cpe_1",
			MAC:          "02:00:00:00:00:01",
		}},
		APReadings: []equipment.RadioReading{{
			DeviceID:       "dev_ap_1",
			Perspective:    "AP",
			At:             "2026-12-02T14:59:10Z",
			RegistrationAt: "2026-12-02T14:59:10Z",
			Clients: []equipment.RadioClient{{
				MAC: "02:00:00:00:00:01",
				Metrics: []equipment.RadioMetric{{
					Name:  "signal",
					Value: -61.0,
					Unit:  "dBm",
					At:    "2026-12-02T14:59:10Z",
				}},
			}},
		}},
	}
	res, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := res.Payloads[0].SessionsSnapshot.Items[0]
	if got.CPEMAC == nil || *got.CPEMAC != "02:00:00:00:00:01" {
		t.Fatalf("expected cpe_mac from radio_links, got %v", got.CPEMAC)
	}
	if got.APID == nil || *got.APID != "dev_ap_1" {
		t.Fatalf("expected ap_id dev_ap_1, got %v", got.APID)
	}
	if got.Signal.DBM == nil || *got.Signal.DBM != -61.0 || got.Signal.Origin != OriginMeasured {
		t.Fatalf("expected measured signal -61.0, got %+v", got.Signal)
	}
	if got.Signal.ObservedAt == nil || *got.Signal.ObservedAt != "2026-12-02T14:59:10Z" {
		t.Fatalf("expected observed_at 2026-12-02T14:59:10Z, got %v", got.Signal.ObservedAt)
	}
	if got.Since == nil || *got.Since != "2026-12-02T12:59:30Z" {
		t.Fatalf("expected since from uptime, got %v", got.Since)
	}
}

func TestSessionBridgeWithoutLinkHasNullMACAPAndUnknownSignal(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	data := SourceData{
		ConcentratorSessions: []ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc_1",
			ObservedAt:     "2026-12-02T14:59:30Z",
			Rows: []equipment.PPRow{{
				Login:   "cliente.bridge",
				Address: "198.51.100.20",
				Caller:  "DE:AD:BE:EF:00:99",
				State:   "ONLINE",
			}},
		}},
	}
	res, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := res.Payloads[0].SessionsSnapshot.Items[0]
	if got.CPEMAC != nil || got.APID != nil {
		t.Fatalf("expected nil cpe_mac and ap_id without link, got mac=%v ap=%v", got.CPEMAC, got.APID)
	}
	if got.Signal.DBM != nil || got.Signal.Origin != OriginUnknown || got.Signal.ObservedAt != nil {
		t.Fatalf("expected unknown nil signal, got %+v", got.Signal)
	}
	if res.Summary.SessionsWithoutCPEMAC != 1 || res.Summary.SessionsWithoutSignal != 1 {
		t.Fatalf("unexpected summary counters: %+v", res.Summary)
	}
}

func TestSessionBlockedOnlinePoolAndOfflineProfile(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	data := SourceData{
		PPPCatalog: []equipment.PPPEntry{
			{Kind: "pool", Name: "pool-bloq", Ranges: "198.51.100.0/24"},
			{Kind: "secret", Name: "offline.bloq", Profile: "plano-bloqueado"},
		},
		ConcentratorSessions: []ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc_1",
			ObservedAt:     "2026-12-02T14:59:30Z",
			Rows: []equipment.PPRow{
				{Login: "online.bloq", Address: "198.51.100.42", State: "ONLINE"},
				{Login: "offline.bloq", State: "OFFLINE", AbsentStart: "2026-12-02T11:00:00Z"},
			},
		}},
	}
	res, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	items := res.Payloads[0].SessionsSnapshot.Items
	if len(items) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(items))
	}
	for _, s := range items {
		if s.State != SessionBlocked || s.StateOrigin != OriginInferred {
			t.Fatalf("expected BLOQUEADO/INFERIDO for %s, got %s/%s", s.Login, s.State, s.StateOrigin)
		}
	}
	if res.Summary.SessionsBlocked != 2 {
		t.Fatalf("expected 2 blocked sessions in summary, got %d", res.Summary.SessionsBlocked)
	}
}

func TestSignalIgnoresNonSignalMetricsLikeChain0(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	data := SourceData{
		ConcentratorSessions: []ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc_1",
			ObservedAt:     "2026-12-02T14:59:30Z",
			Rows:           []equipment.PPRow{{Login: "cli.chain0", State: "ONLINE"}},
		}},
		RadioLinks: []equipment.RadioLink{{
			Concentrator: "dev_conc_1", Login: "cli.chain0", AP: "dev_ap_1", MAC: "02:00:00:00:00:01",
		}},
		APReadings: []equipment.RadioReading{{
			DeviceID: "dev_ap_1", Perspective: "AP",
			Clients: []equipment.RadioClient{{
				MAC: "02:00:00:00:00:01",
				Metrics: []equipment.RadioMetric{
					{Name: "chain0", Unit: "dBm", Value: -58},
					{Name: "tx-signal", Unit: "dBm", Value: -60},
				},
			}},
		}},
	}
	res, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	sess := res.Payloads[0].SessionsSnapshot.Items[0]
	if sess.Signal.DBM != nil || sess.Signal.Origin != OriginUnknown {
		t.Fatalf("expected nil dbm and DESCONHECIDO when only chain0/tx-signal exist, got %+v", sess.Signal)
	}
}

func TestValidateEndpointRequiresTLSOutsideLoopback(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
	}{
		{"https://coletor.exemplo.com", true},
		{"https://coletor.exemplo.com:8443/", true},
		{"http://127.0.0.1:8080", true},
		{"http://[::1]:8080", true},
		{"http://192.0.2.10:8080", false},
		{"http://coletor.exemplo.com", false},
		{"http://localhost:8080", false},
		{"ftp://127.0.0.1", false},
		{"", false},
	}
	for _, tc := range cases {
		_, ok := ValidateEndpoint(tc.raw)
		if ok != tc.want {
			t.Errorf("ValidateEndpoint(%q) = %v, want %v", tc.raw, ok, tc.want)
		}
	}
}

func TestBuildSessionChangesDetectsUpAndDownWithReason(t *testing.T) {
	prev := []equipment.PPRow{
		{Login: "cli.caiu", State: "ONLINE", Caller: "02:00:00:00:00:02", Address: "198.51.100.10"},
		{Login: "cli.ficou", State: "ONLINE", Caller: "02:00:00:00:00:03", Address: "198.51.100.11"},
	}
	curr := []equipment.PPRow{
		{Login: "cli.caiu", State: "OFFLINE", Caller: "02:00:00:00:00:02", AbsentStart: "2026-12-02T15:00:04Z"},
		{Login: "cli.ficou", State: "ONLINE", Caller: "02:00:00:00:00:03", Address: "198.51.100.11"},
		{Login: "cli.subiu", State: "ONLINE", Caller: "02:00:00:00:00:04", Address: "198.51.100.12"},
	}
	changes := BuildSessionChanges(SessionDiffInput{
		ConcentratorID: "dev_conc_1",
		Previous:       prev,
		Current:        curr,
		ObservedAt:     "2026-12-02T15:00:05Z",
		Links:          []equipment.RadioLink{{Concentrator: "dev_conc_1", Login: "cli.caiu", AP: "dev_ap_1", MAC: "02:00:00:00:00:01"}},
		Reasons:        map[string]string{"cli.caiu": "peer not responding"},
		Hash:           testHasher,
	})
	if len(changes) != 2 {
		t.Fatalf("expected 2 changes, got %d: %+v", len(changes), changes)
	}
	assertDownChange(t, changes[0])
	assertUpChange(t, changes[1])
}

func assertDownChange(t *testing.T, down SessionChange) {
	t.Helper()
	if down.Login != "cli.caiu" || down.Change != SessionChangeDown {
		t.Fatalf("unexpected down identity: %+v", down)
	}
	if down.Reason == nil || *down.Reason != "peer not responding" || down.IPAddress != nil {
		t.Fatalf("unexpected down reason/ip: %+v", down)
	}
	if down.CPEMAC == nil || *down.CPEMAC != "02:00:00:00:00:01" || down.APID == nil || *down.APID != "dev_ap_1" {
		t.Fatalf("unexpected down radio metadata: %+v", down)
	}
}

func assertUpChange(t *testing.T, up SessionChange) {
	t.Helper()
	if up.Login != "cli.subiu" || up.Change != SessionChangeUp || up.Reason != nil {
		t.Fatalf("unexpected up identity: %+v", up)
	}
	if up.IPAddress == nil || *up.IPAddress != "198.51.100.12" {
		t.Fatalf("unexpected up ip: %+v", up)
	}
}

func TestBlockedSessionDoesNotGenerateDownChange(t *testing.T) {
	prev := []equipment.PPRow{{Login: "cli.bloq", State: "ONLINE", Blocked: false}}
	curr := []equipment.PPRow{{Login: "cli.bloq", State: "ONLINE", Blocked: true}}
	changes := BuildSessionChanges(SessionDiffInput{
		ConcentratorID: "dev_conc_1",
		Previous:       prev,
		Current:        curr,
		ObservedAt:     "2026-12-02T15:00:05Z",
		Hash:           testHasher,
	})
	if len(changes) != 0 {
		t.Fatalf("blocked online session must not generate DOWN change, got %+v", changes)
	}
}

func TestChunkingSplits12001SessionsIntoThreeParts(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	rows := make([]equipment.PPRow, 12001)
	for i := range rows {
		rows[i] = equipment.PPRow{Login: fmt.Sprintf("user.%05d", i), State: "ONLINE"}
	}
	data := SourceData{
		ConcentratorSessions: []ConcentratorSessionBatch{{
			ConcentratorID: "dev_conc_1",
			ObservedAt:     "2026-12-02T14:59:00Z",
			Rows:           rows,
		}},
	}
	res, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sessParts []*SessionsSnapshot
	for i := range res.Payloads {
		if res.Payloads[i].SessionsSnapshot != nil {
			sessParts = append(sessParts, res.Payloads[i].SessionsSnapshot)
		}
	}
	if len(sessParts) != 3 {
		t.Fatalf("expected 3 session parts, got %d", len(sessParts))
	}
	snapID := sessParts[0].SnapshotID
	total := 0
	for i, part := range sessParts {
		if part.SnapshotID != snapID || part.Parts != 3 || part.Part != i+1 {
			t.Fatalf("unexpected part metadata at %d: %+v", i, part)
		}
		if len(part.Items) > MaxSnapshotItems {
			t.Fatalf("part %d exceeded limit: %d", i+1, len(part.Items))
		}
		total += len(part.Items)
	}
	if total != 12001 {
		t.Fatalf("expected 12001 total sessions, got %d", total)
	}
}

func TestEventsFilterKindsRetentionAndDeterministicID(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	dup := equipment.EventRow{
		DeviceID: "dev_1",
		Kind:     "PPP_SESSION",
		Subject:  "cliente.a",
		Started:  "2026-12-02T14:00:00Z",
		Ended:    "2026-12-02T14:10:00Z",
		Reason:   "peer not responding",
	}
	data := SourceData{
		Events: []equipment.EventRow{
			dup,
			dup,
			{DeviceID: "dev_1", Kind: "IDENTITY", Subject: "dev_1", Started: "2026-12-02T14:00:00Z"},
			{DeviceID: "dev_1", Kind: "PORT_CHANGE", Subject: "ether1", Started: "2026-12-02T14:00:00Z"},
			{DeviceID: "dev_1", Kind: "WALLET_REMOVED", Subject: "cli", Started: "2026-12-02T14:00:00Z"},
			{DeviceID: "dev_1", Kind: "REBOOT", Subject: "old", Started: "2026-11-20T14:00:00Z"},
		},
	}
	first, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Payloads[0].Events) != 1 {
		t.Fatalf("expected 1 allowed recent deduplicated event, got %d", len(first.Payloads[0].Events))
	}
	if first.Payloads[0].Events[0].EventID != second.Payloads[0].Events[0].EventID {
		t.Fatalf("expected deterministic event_id across reads")
	}
}

func TestInventoryExcludesTrashMapsKindsInactiveAndInferredLinks(t *testing.T) {
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	data := SourceData{
		Devices: []DeviceRecord{
			{Device: equipment.Device{ID: "d_trash", Name: "Lixo", Active: true, TrashedAt: "2026-12-01T10:00:00Z"}, BaseRole: equipment.RoleAP},
			{Device: equipment.Device{ID: "d_inact", Name: "Inativo", Active: false}, BaseRole: equipment.RoleAP, PresenceState: "ONLINE"},
			{
				Device:    equipment.Device{ID: "d_ptp", Name: "Enlace", Active: true},
				RadioRole: equipment.RolePTP, BaseRole: equipment.RoleAP, PresenceState: "ONLINE",
			},
			{Device: equipment.Device{ID: "d_conc", Name: "Conc", Active: true}, BaseRole: equipment.RoleConcentrator, PresenceState: "ONLINE"},
			{Device: equipment.Device{ID: "d_ap", Name: "AP", Active: true}, BaseRole: equipment.RoleAP, PresenceState: "ONLINE"},
			{Device: equipment.Device{ID: "d_cpe", Name: "CPE", Active: true}, BaseRole: equipment.RoleCPE, PresenceState: "OFFLINE"},
			{Device: equipment.Device{ID: "d_edge", Name: "Borda", Active: true}, InventoryRole: equipment.RoleEdge},
			{Device: equipment.Device{ID: "d_ups", Name: "Nobreak", Active: true}, InventoryRole: equipment.RoleUPS},
			{Device: equipment.Device{ID: "d_other", Name: "Outro", Active: true}},
		},
		RadioLinks:   []equipment.RadioLink{{Concentrator: "d_conc", Login: "c1", CPE: "d_cpe", AP: "d_ap"}},
		InterfaceAPs: []equipment.InterfaceAPs{{Concentrator: "d_conc", APs: []string{"d_ap", "d_trash"}}},
	}
	res, err := BuildPreview(now, data, testHasher, nil)
	if err != nil {
		t.Fatal(err)
	}
	inv := res.Payloads[0].InventorySnapshot
	byID := map[string]EquipmentItem{}
	for _, e := range inv.Equipment {
		byID[e.ID] = e
	}
	if _, found := byID["d_trash"]; found {
		t.Fatal("trashed device must be excluded")
	}
	if byID["d_inact"].State != EquipmentUnknown {
		t.Fatalf("inactive device must be DESCONHECIDO, got %s", byID["d_inact"].State)
	}
	if byID["d_ptp"].Kind != KindPTP || byID["d_conc"].Kind != KindConcentrator ||
		byID["d_edge"].Kind != KindRouter || byID["d_ups"].Kind != KindOther || byID["d_other"].Kind != KindUnknown {
		t.Fatalf("unexpected kind mapping: %+v", byID)
	}
	if len(inv.Links) != 2 {
		t.Fatalf("expected 2 inferred links (excluding trashed), got %+v", inv.Links)
	}
	for _, l := range inv.Links {
		if l.Origin != OriginInferred {
			t.Fatalf("expected INFERIDO link origin, got %s", l.Origin)
		}
	}
}
