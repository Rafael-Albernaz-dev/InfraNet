package deviceparse

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestConcentratorClockRespectsRouterOffsetAndBothDateFormats(t *testing.T) {
	observed := time.Date(2026, time.November, 25, 17, 1, 1, 0, time.UTC)
	for _, date := range []string{"nov/25/2026", "2026-11-25"} {
		row, code := ParseConcentratorOutput("clock", "date: "+date+"\ntime: 14:00:00\ngmt-offset: -03:00\n", observed)
		if code != equipment.OK || len(row) != 1 || row[0].Conc == nil || row[0].Conc.Fields["difference"] != "-61" {
			t.Fatalf("clock difference was not decoded for %q: %s", date, code)
		}
	}
}
