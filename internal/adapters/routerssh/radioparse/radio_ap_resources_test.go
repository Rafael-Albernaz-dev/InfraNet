package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestRadioAPProjectsObservedResourceMetrics(t *testing.T) {
	body, err := os.ReadFile("testdata/ap_p02_resource_projection.txt")
	if err != nil {
		t.Fatal(err)
	}
	parts := regexp.MustCompile(`(?m)^L07-[A-Z-]+$
?`).Split(string(body), -1)
	if len(parts) != 8 {
		t.Fatal("missing resource or CPU markers")
	}
	reading := &equipment.RadioReading{}
	if !parseRadioAPCPU(reading, radioColon(parts[1]), parts[4], parts[6]) || len(reading.Metrics) != 2 {
		t.Fatalf("resource metrics missing: %+v", reading.Metrics)
	}
	cpu, memory := reading.Metrics[0], reading.Metrics[1]
	if cpu.Name != "cpu" || cpu.Value != 92 || memory.Name != "memory" || math.Abs(memory.Value-49.375) > 0.001 {
		t.Fatalf("unexpected resource metrics: %+v", reading.Metrics)
	}
}

func TestRadioAPKeepsResourcesWhenHealthPrintIsEmpty(t *testing.T) {
	original := readRadioGolden(t, "l07_ap_v6_p02_real.txt")
	sample, err := os.ReadFile("../deviceparse/testdata/access_health_p02.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, scan, _ := strings.Cut(string(sample), "      voltage:")
	health, _, _ := strings.Cut(scan, "# P02 operations")
	if health == "" {
		t.Fatal("missing measured health sample")
	}
	for _, body := range []string{"", "      voltage:" + health} {
		text := strings.Replace(original, "\nL07-DONE", "\nL07-HEALTH\n"+body+"\nL07-DONE", 1)
		reading, code := ParseRadioAP(text)
		if code != equipment.OK || len(reading.Metrics) < 1 || reading.Metrics[0].Name != "cpu" {
			t.Fatalf("health interrupted AP reading: %s", code)
		}
		metrics := map[string]float64{}
		for _, metric := range reading.Metrics {
			metrics[metric.Name] = metric.Value
		}
		if body == "" && (metrics["voltage"] != 0 || metrics["temperature"] != 0) {
			t.Fatalf("empty health introduced sensor values: %v", metrics)
		}
		if body != "" && (metrics["voltage"] != 25.2 || metrics["temperature"] != 41) {
			t.Fatalf("observed sensors missing: %v", metrics)
		}
	}
}
