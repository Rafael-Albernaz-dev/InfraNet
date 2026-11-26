package deviceparse

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestGroupedConcentratorServicesMatchesSeparateReads(t *testing.T) {
	for _, family := range []string{equipment.RouterFamilyV6, equipment.RouterFamilyV7} {
		t.Run(family, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "concentrator_services_"+family+".golden"))
			if err != nil {
				t.Fatal(err)
			}
			actual, code := ParseConcServices(string(raw), time.Time{})
			if code != equipment.OK {
				t.Fatalf("grouped reply rejected: %s", code)
			}
			separate := separateServiceRows(t, raw, family)
			if len(actual) != 10 || !reflect.DeepEqual(actual, separate) {
				t.Fatalf("grouped read changed the projected rows: %d vs %d", len(actual), len(separate))
			}
			encoded, err := json.Marshal(actual)
			if err != nil || strings.Contains(string(encoded), "fixture-community-canary") ||
				strings.Contains(string(encoded), "community") {
				t.Fatal("SNMP secret reached the grouped projection")
			}
		})
	}
}

func TestConcentratorServicesFieldsCommandUsesOnlyTheVisibleProperties(t *testing.T) {
	want := []string{
		"/snmp get enabled", "/snmp get trap-target",
		"/tool mac-server get allowed-interface-list", "/tool mac-server mac-winbox get allowed-interface-list",
		"/ip neighbor discovery-settings get discover-interface-list",
		"/tool bandwidth-server get enabled", "/tool bandwidth-server get authenticate",
		"/ip proxy get enabled", "/ip proxy get port", "/ip socks get enabled", "/ip socks get port", "/ip upnp get enabled",
	}
	reads := regexp.MustCompile(`/[^\[\]]+ get [a-z-]+`).FindAllString(ConcServicesFieldsCommand, -1)
	if !reflect.DeepEqual(reads, want) {
		t.Fatalf("unexpected field reads: %v", reads)
	}
	var listFields []string
	for _, field := range regexp.MustCompile(`\$b1row->"([a-z-]+)"`).FindAllStringSubmatch(ConcServicesFieldsCommand, -1) {
		listFields = append(listFields, field[1])
	}
	if !reflect.DeepEqual(listFields, []string{"dynamic", "name", "port", "address", "disabled", "vrf"}) ||
		!strings.Contains(ConcServicesFieldsCommand, "[/ip service print as-value]") ||
		regexp.MustCompile(`\b(?:set|add|remove|enable|disable|export|community|password)\b`).MatchString(ConcServicesFieldsCommand) {
		t.Fatal("the list projection must be read-only and leave out private and unused fields")
	}
}

func separateServiceRows(t *testing.T, raw []byte, family string) []equipment.PPReadRow {
	t.Helper()
	var result []equipment.PPReadRow
	for _, command := range ConcCommandsForScope(equipment.ConcServices, family) {
		if strings.Count(ConcServicesCommand, command.Text) != 1 {
			t.Fatalf("changed or repeated probed read %s", command.Name)
		}
		start := strings.Index(string(raw), servicesMarker+command.Name+"\n")
		if start < 0 {
			t.Fatalf("fixture missing %s", command.Name)
		}
		single := string(raw)[start+len(servicesMarker+command.Name+"\n"):]
		// ignored: the last fixture block may have no following delimiter.
		single, _, _ = strings.Cut(single, "\n"+servicesMarker)
		rows, code := ParseConcentratorOutput(command.Name, single, time.Time{})
		if code != equipment.OK {
			t.Fatalf("separate %s rejected: %s", command.Name, code)
		}
		result = append(result, rows...)
	}
	return result
}
