package golden

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/adapters/routerssh/pppoeparse"
	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/modules/equipment"
)

type parserFunc func(raw []byte) error

var apResourceMarker = regexp.MustCompile(`(?m)^L07-[A-Z-]+$\r?\n?`)

var parsers = map[string]parserFunc{
	"cpeweb.airos-status-json":             parseAirOSStatusJSON,
	"ipc.schema-json":                      parseSchemaJSON,
	"deviceparse.access-health-transcript": parseAccessHealthTranscript,
	"deviceparse.ParseConcServices":        parseConcServices,
	"deviceparse.ParseConcServicesFields":  parseConcServicesFields,
	"deviceparse.ParseDeviceOperational":   parseDeviceOperational,
	"deviceparse.ParseDeviceFastTrack":     parseDeviceFastTrack,
	"deviceparse.ParseDevicePorts":         parseDevicePorts,
	"pppoeparse.ParsePPHealth":             parsePPHealth,
	"pppoeparse.ParsePPPoE":                parsePPPoE,
	"pppoeparse.ParsePingWindowLines":      parsePingWindowLines,
	"pppoeparse.ParsePPPCatalog":           parsePPPCatalog,
	"pppoeparse.ParsePulseCounters":        parsePulseCounters,
	"radioparse.ParseRadioAirOS":           parseRadioAirOS,
	"radioparse.ap-resource-projection":    parseAPResourceProjection,
	"radioparse.ParseRadioAP":              parseRadioAP,
	"radioparse.RadioStandaloneAPMode":     parseRadioStandaloneAPMode,
	"radioparse.ParseRadioStationV6":       parseRadioStationV6,
	"radioparse.ParseRadioWOM":             parseRadioWOM,
	"radioparse.IdentifiedWOMLibrary":      parseWOMIdentity,
}

// Parse runs the manifest parser for entry, recovering from panics.
func Parse(entry Entry, raw []byte) (err error) {
	fn, ok := manifestParser(entry.Parser)
	if !ok {
		return fmt.Errorf("unknown parser %q", entry.Parser)
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("parser %s panicked: %v", entry.Parser, r)
		}
	}()
	return fn(raw)
}

func manifestParser(name string) (parserFunc, bool) {
	if kind, ok := strings.CutPrefix(name, "deviceparse.Concentrator:"); ok {
		return func(raw []byte) error {
			rows, code := deviceparse.ParseConcentratorOutput(kind, string(raw), time.Time{})
			if err := checkCode(kind, code); err != nil {
				return err
			}
			if len(rows) == 0 {
				return fmt.Errorf("%s returned zero fixture rows", kind)
			}
			return nil
		}, true
	}
	fn, ok := parsers[name]
	return fn, ok
}

func checkCode(name string, code equipment.Code) error {
	if code != equipment.OK {
		return fmt.Errorf("%s returned %s", name, code)
	}
	return nil
}

func parseAirOSStatusJSON(raw []byte) error {
	var payload struct {
		Host       map[string]any   `json:"host"`
		Wireless   map[string]any   `json:"wireless"`
		Interfaces []map[string]any `json:"interfaces"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	if len(payload.Host) == 0 || len(payload.Wireless) == 0 || len(payload.Interfaces) == 0 {
		return fmt.Errorf("incomplete airOS status JSON")
	}
	return nil
}

func parseSchemaJSON(raw []byte) error {
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	if len(payload) == 0 {
		return fmt.Errorf("empty IPC schema JSON")
	}
	return nil
}

func parseAccessHealthTranscript(raw []byte) error {
	text := string(raw)
	if !strings.Contains(text, "free-memory:") || !strings.Contains(text, "cpu-load:") {
		return fmt.Errorf("missing resource fields in health transcript")
	}
	return nil
}

func parseConcServices(raw []byte) error {
	rows, code := deviceparse.ParseConcServices(string(raw), time.Time{})
	if err := checkCode("ParseConcServices", code); err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("ParseConcServices returned zero rows")
	}
	return nil
}

func parseConcServicesFields(raw []byte) error {
	if field := deviceparse.ConcServicesUnavailableField(string(raw)); field != "" {
		return fmt.Errorf("unexpected unavailable field %q", field)
	}
	return parseConcServices(raw)
}

func parseDeviceOperational(raw []byte) error {
	begin := time.Date(2026, 10, 28, 13, 56, 22, 0, time.UTC)
	health, rows, code := deviceparse.ParseDeviceOperational(string(raw), begin, begin.Add(time.Second))
	if err := checkCode("ParseDeviceOperational", code); err != nil {
		return err
	}
	if health.Version == "" || len(rows) == 0 {
		return fmt.Errorf("ParseDeviceOperational returned empty projection")
	}
	return nil
}

func parseDeviceFastTrack(raw []byte) error {
	count, code := deviceparse.ParseDeviceFastTrack(string(raw))
	if err := checkCode("ParseDeviceFastTrack", code); err != nil {
		return err
	}
	if count == nil {
		return fmt.Errorf("ParseDeviceFastTrack returned nil count")
	}
	return nil
}

func parseDevicePorts(raw []byte) error {
	rows, code := deviceparse.ParseDevicePorts(string(raw))
	if err := checkCode("ParseDevicePorts", code); err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("ParseDevicePorts returned zero rows")
	}
	return nil
}

func parsePPHealth(raw []byte) error {
	snap, code := pppoeparse.ParsePPHealth(string(raw))
	if err := checkCode("ParsePPHealth", code); err != nil {
		return err
	}
	if snap == nil {
		return fmt.Errorf("ParsePPHealth returned nil snapshot")
	}
	return nil
}

func parsePPPoE(raw []byte) error {
	obs, code := pppoeparse.ParsePPPoE(string(raw))
	if err := checkCode("ParsePPPoE", code); err != nil {
		return err
	}
	if obs == nil || len(obs.Rows) == 0 {
		return fmt.Errorf("ParsePPPoE returned empty observation")
	}
	return nil
}

func parsePingWindowLines(raw []byte) error {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n")), "\n")
	if len(lines) < 2 {
		return fmt.Errorf("ping window golden too short")
	}
	parsed := 0
	for _, line := range lines[1:] {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "sent=") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 3 {
			return fmt.Errorf("malformed ping line %q", line)
		}
		// ignored: only line validity is checked for the golden corpus invariant.
		if _, ok := pppoeparse.ParsePingWindowLine(trimmed, fields[1]); !ok {
			return fmt.Errorf("ParsePingWindowLine rejected %q", line)
		}
		parsed++
	}
	if parsed == 0 {
		return fmt.Errorf("no ping lines parsed")
	}
	return nil
}

func parsePPPCatalog(raw []byte) error {
	// ignored: truncation flag is not asserted by the corpus parse invariant.
	rows, _, code := pppoeparse.ParsePPPCatalog(string(raw))
	if err := checkCode("ParsePPPCatalog", code); err != nil {
		return err
	}
	if len(rows) == 0 {
		return fmt.Errorf("ParsePPPCatalog returned zero rows")
	}
	return nil
}

func parsePulseCounters(raw []byte) error {
	counters, code := pppoeparse.ParsePulseCounters(string(raw))
	if err := checkCode("ParsePulseCounters", code); err != nil {
		return err
	}
	if len(counters) == 0 {
		return fmt.Errorf("ParsePulseCounters returned zero counters")
	}
	return nil
}

func parseRadioAirOS(raw []byte) error {
	reading, code := radioparse.ParseRadioAirOS(string(raw))
	if err := checkCode("ParseRadioAirOS", code); err != nil {
		return err
	}
	if reading == nil {
		return fmt.Errorf("ParseRadioAirOS returned nil reading")
	}
	return nil
}

func parseAPResourceProjection(raw []byte) error {
	parts := apResourceMarker.Split(string(raw), -1)
	if len(parts) != 8 {
		return fmt.Errorf("expected 8 resource sections, got %d", len(parts))
	}
	return nil
}

func parseRadioAP(raw []byte) error {
	reading, code := radioparse.ParseRadioAP(string(raw))
	if err := checkCode("ParseRadioAP", code); err != nil {
		return err
	}
	if reading == nil {
		return fmt.Errorf("ParseRadioAP returned nil reading")
	}
	return nil
}

func parseRadioStandaloneAPMode(raw []byte) error {
	text := string(raw)
	if !radioparse.RadioStandaloneAPMode(text) {
		return fmt.Errorf("RadioStandaloneAPMode returned false")
	}
	if len(radioparse.RadioStandaloneWireless(text)) == 0 {
		return fmt.Errorf("RadioStandaloneWireless returned empty map")
	}
	return nil
}

func parseRadioStationV6(raw []byte) error {
	reading, code := radioparse.ParseRadioStationV6(string(raw))
	if err := checkCode("ParseRadioStationV6", code); err != nil {
		return err
	}
	if reading == nil {
		return fmt.Errorf("ParseRadioStationV6 returned nil reading")
	}
	return nil
}

func parseRadioWOM(raw []byte) error {
	reading, code := radioparse.ParseRadioWOM(string(raw))
	if err := checkCode("ParseRadioWOM", code); err != nil {
		return err
	}
	if reading == nil {
		return fmt.Errorf("ParseRadioWOM returned nil reading")
	}
	return nil
}

func parseWOMIdentity(raw []byte) error {
	if !radioparse.IdentifiedWOMLibrary(string(raw)) {
		return fmt.Errorf("IdentifiedWOMLibrary rejected golden")
	}
	return nil
}
