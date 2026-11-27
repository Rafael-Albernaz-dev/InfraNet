package routerssh

import (
	"fmt"
	"testing"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

func TestAddressListSearchRunsBeforePaginationAndMatchesSessionLogin(t *testing.T) {
	target := &equipment.PPReadTarget{
		AddressQuery: &equipment.ConcAddressQuery{List: "lista-1", Search: "cliente", Page: 1},
	}
	conn := &ppConnection{stream: func(command string, emit func(string) equipment.Code) equipment.Code {
		if command == deviceparse.ConcAddressPPPoECommand {
			return emitEvenConcentratorSessions(emit)
		}
		for i := 1; i <= 54; i++ {
			line := fmt.Sprintf("%2d D list=lista-1 address=192.0.2.%d timeout=2m", i, i)
			if code := emit(line); code != equipment.OK {
				return code
			}
		}
		return equipment.OK
	}}
	result := &equipment.PPReadResult{Scope: equipment.ConcAddressListPage}
	if code := readAddressListPage(conn, target, result); code != equipment.OK {
		t.Fatal(code)
	}
	if len(result.Rows) != 3 || result.Rows[0].Conc.Fields["total"] != "27" ||
		result.Rows[1].Conc.Fields["login"] != "cliente-0052" || result.Rows[2].Conc.Fields["address"] != "192.0.2.54" {
		t.Fatalf("expected the last two of 27 matching sessions, got %d rows", len(result.Rows))
	}
}

func emitEvenConcentratorSessions(emit func(string) equipment.Code) equipment.Code {
	for i := 2; i <= 54; i += 2 {
		if code := emit(fmt.Sprintf("192.0.2.%d\tcliente-%04d", i, i)); code != equipment.OK {
			return code
		}
	}
	return equipment.OK
}

func TestFirewallLoadFallsBackOnMeanOrP95AndKeepsTheSaferCadence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		sample func(int) int
		slow   bool
	}{
		{"mean_boundary", func(int) int { return 2 }, false},
		{"mean", func(int) int { return 3 }, true},
		{"p95", func(i int) int {
			if i >= 28 {
				return 6
			}
			return 0
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var load firewallLoad
			for i := range load.samples {
				load.record(tc.sample(i))
			}
			if load.slow != tc.slow {
				t.Fatalf("slow cadence: %v, expected %v", load.slow, tc.slow)
			}
			for range load.samples {
				load.record(0)
			}
			if load.slow != tc.slow {
				t.Fatal("cadence changed again")
			}
		})
	}
}
