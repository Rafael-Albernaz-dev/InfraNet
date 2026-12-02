package aidiag

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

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
		devices[i] = equipment.Device{ID: fmt.Sprintf("d%03d", i), Name: fmt.Sprintf("Fixture-%03d", i)}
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
	if err != nil || reader.calls != 3 || len(snapshot.sessions) != 600 || time.Since(started) > 2*time.Second {
		t.Fatalf("preparation: %d calls, %d sessions, %s, %v", reader.calls, len(snapshot.sessions), time.Since(started), err)
	}
	t.Logf("150 devices and 600 sessions: three reader calls in %s", time.Since(started))
	clock = clock.Add(59 * time.Second)
	if _, err := cache.get(t.Context(), reader, "company-synthetic", now); err != nil || reader.calls != 3 {
		t.Fatalf("cache missed before expiry: %d, %v", reader.calls, err)
	}
	clock = clock.Add(time.Second)
	if _, err := cache.get(t.Context(), reader, "company-synthetic", now); err != nil || reader.calls != 6 {
		t.Fatalf("cache did not expire: %d, %v", reader.calls, err)
	}
}

func TestNetworkContextContainsAllPilotDevicesAndCapsBytes(t *testing.T) {
	var snapshot preparationSnapshot
	aliases := map[string]string{}
	for i := range 150 {
		id := fmt.Sprintf("inventory-%d", i)
		snapshot.devices = append(snapshot.devices, equipment.Device{
			ID: id, Name: "Private Device", GroupID: "Private Group", Role: equipment.RoleCPE,
		})
		aliases[id] = fmt.Sprintf("equip-%04d", i+1)
	}
	rows, events := networkLines(snapshot, aliases, nil)
	text := fitNetworkContext(rows, events)
	if len(text) > maxNetworkContextBytes || !strings.Contains(text, "equip-0150 CPE") || strings.Contains(text, "Private") {
		t.Fatalf("network projection: %d bytes, final row present %t", len(text), strings.Contains(text, "equip-0150 CPE"))
	}
}
