package deviceparse

import (
	"infradesktop/internal/modules/equipment"
	"os"
	"strings"
	"testing"
	"time"
)

func TestHealthVoltageParsedAcrossV6AndV7AndMissingNeverZero(t *testing.T) {
	data, err := os.ReadFile("testdata/device_monitoring_v6_6_49_18.txt")
	if err != nil {
		t.Fatal(err)
	}
	begin := time.Date(2026, 10, 28, 13, 56, 22, 0, time.UTC)
	h, _, code := ParseDeviceOperational(string(data), begin, begin.Add(time.Second))
	if code != equipment.OK || h.Voltage != nil {
		t.Fatalf("v6 golden without voltage must stay nil, got %v (%s)", h.Voltage, code)
	}
	for _, version := range []string{"6.49.18", "7.14.3"} {
		for _, line := range []string{"R\tvoltage\t?", "R\tvoltage\t=", "R\tvoltage\t=0", "R\tvoltage\t=0V"} {
			body := strings.Replace(opFixture(version), "R\ttemperature\t?", "R\ttemperature\t?\n"+line, 1)
			parsed, _, c := ParseDeviceOperational(body, begin, begin.Add(time.Second))
			if c != equipment.OK || parsed.Voltage != nil {
				t.Fatalf("%s %q became known voltage: %v (%s)", version, line, parsed.Voltage, c)
			}
		}
		valid := strings.Replace(opFixture(version), "R\ttemperature\t?", "R\ttemperature\t=40\nR\tvoltage\t=26.2V", 1)
		parsed, _, c := ParseDeviceOperational(valid, begin, begin.Add(time.Second))
		if c != equipment.OK || parsed.Voltage == nil || *parsed.Voltage != 26.2 {
			t.Fatalf("%s valid voltage lost: %v (%s)", version, parsed.Voltage, c)
		}
	}
	if !strings.Contains(DeviceOperationalCommand, `/system health get voltage`) ||
		!strings.Contains(DeviceOperationalCommand, `find where name=\"voltage\"`) {
		t.Fatal("operational command missing v6 or v7 voltage probe")
	}
}
