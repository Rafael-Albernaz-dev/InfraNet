package aidiag

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

type countedPreparation struct {
	*MemoryReader
	calls int
}

func (r *countedPreparation) ListDevices(ctx context.Context, company string) ([]equipment.Device, domaidiag.Code) {
	r.calls++
	return r.MemoryReader.ListDevices(ctx, company)
}

func (r *countedPreparation) ListEvents(
	ctx context.Context, company, device string, since time.Duration, kind string,
) ([]domaidiag.StoredEvent, domaidiag.Code) {
	r.calls++
	return r.MemoryReader.ListEvents(ctx, company, device, since, kind)
}

func (r *countedPreparation) ListPPPoESessions(
	ctx context.Context, company, device string,
) ([]domaidiag.StoredPPPoESession, domaidiag.Code) {
	r.calls++
	return r.MemoryReader.ListPPPoESessions(ctx, company, device)
}

func TestPreparationReadsCompanyInThreeOperationsAndCachesOneMinute(t *testing.T) {
	devices := make([]equipment.Device, 150)
	sessions := make([]domaidiag.StoredPPPoESession, 600)
	for i := range devices {
		devices[i] = equipment.Device{
			ID:      fmt.Sprintf("d%03d", i),
			Name:    fmt.Sprintf("Fixture-%03d", i),
			Address: fmt.Sprintf("192.0.2.%d", (i%250)+1),
			Role:    equipment.RoleCPE,
		}
	}
	for i := range sessions {
		sessions[i] = domaidiag.StoredPPPoESession{Login: fmt.Sprintf("subscriber-%04d", i)}
	}
	reader := &countedPreparation{MemoryReader: NewMemoryReader(devices...)}
	reader.Sessions = sessions
	clock := time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)
	now := func() time.Time { return clock }
	cache := &PreparationCache{}
	started := time.Now()
	snapshot, err := cache.get(t.Context(), reader, "company-synthetic", now)
	elapsed := time.Since(started)
	if err != nil || reader.calls != 3 || len(snapshot.sessions) != 600 || elapsed > time.Second {
		t.Fatalf("preparation: %d calls, %d sessions, %s, %v", reader.calls, len(snapshot.sessions), elapsed, err)
	}
	conn := NewCLIConnector(nil, nil)
	conn.now = now
	conn.SetReader(reader)
	prepStart := time.Now()
	prepared, err := conn.prepareQuestion(t.Context(), AskRequest{
		Question: "Quais APs cairam?",
		Cache:    cache,
		Session: domaidiag.SessionContext{
			Authenticated: true, UserName: "adm1", Role: access.RoleAdmin, CompanyID: "company-synthetic", LocalPC: true,
		},
	}, preparedQuestion{})
	if err != nil || time.Since(prepStart) > time.Second || !strings.Contains(prepared.prompt, "Fixture-149") {
		t.Fatalf("prepareQuestion failed: %v %s", err, time.Since(prepStart))
	}
	t.Logf("150 devices and 600 sessions prepared in %s", elapsed)
	clock = clock.Add(59 * time.Second)
	if _, err := cache.get(t.Context(), reader, "company-synthetic", now); err != nil || reader.calls != 3 {
		t.Fatalf("cache missed before expiry: %d, %v", reader.calls, err)
	}
	clock = clock.Add(time.Second)
	if _, err := cache.get(t.Context(), reader, "company-synthetic", now); err != nil || reader.calls != 6 {
		t.Fatalf("cache did not expire: %d, %v", reader.calls, err)
	}
}

func TestNetworkContextContainsAllPilotDevicesWithRealNamesAndCapsBytes(t *testing.T) {
	var snapshot preparationSnapshot
	for i := range 150 {
		snapshot.devices = append(snapshot.devices, equipment.Device{
			ID:      fmt.Sprintf("inventory-%d", i),
			Name:    fmt.Sprintf("AP-Torre-%03d", i),
			Address: fmt.Sprintf("192.0.2.%d", (i%250)+1),
			GroupID: "Torre Norte",
			Role:    equipment.RoleCPE,
		})
	}
	text := networkContext(snapshot)
	if len(text) > maxNetworkContextBytes || !strings.Contains(text, "AP-Torre-149 192.0.2.150 CPE") {
		t.Fatalf("network projection: %d bytes, final row present %t", len(text), strings.Contains(text, "AP-Torre-149 192.0.2.150 CPE"))
	}
	if strings.Contains(text, "equip-0") {
		t.Fatalf("network projection still contains pseudonymized aliases: %s", text)
	}
}

func TestPreparationHidesOnlyLegacyEmptyLogGap(t *testing.T) {
	dev := equipment.Device{ID: "ap-1", Name: "AP-NORTE", Address: "192.0.2.10", Role: equipment.RoleAP}
	reader := NewMemoryReader(dev)
	reader.Events = []domaidiag.StoredEvent{
		{Kind: "LOG_GAP", DeviceID: "ap-1", At: "2026-12-10T08:00:00Z", Reason: ""},
		{Kind: "LOG_GAP", DeviceID: "ap-1", At: "2026-12-10T08:30:00Z", Reason: "2026-12-10T08:02:00Z -> 2026-12-10T08:28:00Z"},
	}
	listed, code := reader.ListEvents(t.Context(), "company-1", "", 24*time.Hour, "")
	if code != domaidiag.CodeOK || len(listed) != 1 || listed[0].Reason == "" {
		t.Fatalf("expected only real LOG_GAP with interval in ListEvents, got code=%s events=%+v", code, listed)
	}
	text := networkContext(preparationSnapshot{devices: []equipment.Device{dev}, events: reader.Events})
	if strings.Contains(text, "alertas_abertos=") {
		t.Fatalf("historical log gaps must not count as open: %s", text)
	}
}

func TestPreparationCountsOnlyEventsExplicitlyOpen(t *testing.T) {
	events := []domaidiag.StoredEvent{
		{Kind: "PORT_DOWN", State: equipment.EventClosed, DeviceID: "fixture"},
		{Kind: "PORT_DOWN", State: equipment.EventOpen, DeviceID: "fixture"},
		{Kind: "LOG_GAP", State: equipment.EventPoint, DeviceID: "fixture", Reason: "Lacuna anterior"},
	}
	if got := eventSummary(events, map[string]string{"fixture": "Roteador"}); len(got) != 1 || got[0] != "Roteador alertas_abertos=1\n" {
		t.Fatalf("open alerts: %v", got)
	}
}
