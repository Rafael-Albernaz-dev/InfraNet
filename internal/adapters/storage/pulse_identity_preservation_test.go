package storage

import (
	"context"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/pulse"
)

func TestBlankedInvalidIdentityKeepsPreviousValueAndMetricsWithoutIdentityEvent(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ctx := context.Background()
	t0 := time.Now().UTC().Add(-5 * time.Minute).Truncate(time.Second)

	first, fault := deviceparse.ParseLiveReading("L\t1\t1h2m3s\t12\t8\tAP-NORTE\t6.49.19\tRB912UAG\n")
	if fault != pulse.ReadOK {
		t.Fatal(fault)
	}
	first.Started, first.At = t0.Add(-time.Second), t0
	if code := j.st.SavePulseReading(ctx, companyX, target, first); code != equipment.OK {
		t.Fatal(code)
	}

	second, fault := deviceparse.ParseLiveReading("L\t1\t1h3m3s\t24\t11\tAP\x01RUIM\t" +
		"6.49.19\tRB912UAG\n")
	if fault != pulse.ReadOK || second.Identity != "" {
		t.Fatalf("expected blanked invalid identity with ReadOK, got fault=%s identity=%q", fault, second.Identity)
	}
	second.Started, second.At = t0.Add(59*time.Second), t0.Add(time.Minute)
	if code := j.st.SavePulseReading(ctx, companyX, target, second); code != equipment.OK {
		t.Fatal(code)
	}

	var savedIdentity, savedFirmware, savedModel string
	if err := j.st.unit.QueryRowContext(ctx,
		"SELECT identity,firmware,model FROM device_identity_checkpoint WHERE device_id=?",
		target.Device.ID).Scan(&savedIdentity, &savedFirmware, &savedModel); err != nil {
		t.Fatal(err)
	}
	if savedIdentity != "AP-NORTE" || savedFirmware != "6.49.19" || savedModel != "RB912UAG" {
		t.Fatalf("previous valid values not preserved: identity=%q firmware=%q model=%q",
			savedIdentity, savedFirmware, savedModel)
	}
	if events := aceiteEvCount(t, j, "SELECT COUNT(*) FROM events WHERE kind='IDENTITY'"); events != 0 {
		t.Fatalf("blanked invalid identity must never emit IDENTITY event: got %d", events)
	}
}
