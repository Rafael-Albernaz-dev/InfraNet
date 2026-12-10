package presentation

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestOperationalCSVExpiresBothSidesOfSavedRegistration(t *testing.T) {
	rx, tx := -65.0, -57.0
	row := equipment.PPRow{APStation: &equipment.APStation{AP: "ap"}}
	now := time.Now()
	row.APSignal = &equipment.APStationSignal{At: equipment.PPTime(now.Add(-14 * time.Minute)), RX: &rx, TX: &tx}
	values := operationalCSVValues(row, nil)
	if values[len(values)-2] != "-65 dBm" || values[len(values)-1] != "-57 dBm" {
		t.Fatalf("Registration with 14 minutes should be exported: %v", values[len(values)-2:])
	}
	row.APSignal.At = equipment.PPTime(now.Add(-16 * time.Minute))
	values = operationalCSVValues(row, nil)
	if values[len(values)-2] != "—" || values[len(values)-1] != "—" {
		t.Fatalf("Registration with 16 minutes should not be exported as current: %v", values[len(values)-2:])
	}
}
