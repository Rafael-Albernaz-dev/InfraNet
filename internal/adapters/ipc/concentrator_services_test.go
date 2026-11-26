package ipc

import (
	"context"
	"os"
	"testing"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
)

func TestConcentratorServicesReadsOnceThroughSSH(t *testing.T) {
	raw, err := os.ReadFile("../routerssh/deviceparse/testdata/concentrator_services_v6.golden")
	if err != nil {
		t.Fatal(err)
	}
	j := newPPJourney(t, sshfixture.Config{Family: equipment.RouterFamilyV6, Command: func(command string) (string, bool) {
		return string(raw), command == deviceparse.ConcServicesCommand
	}})
	setConcentratorTestRole(t, j)
	before := j.peer.Commands.Load()
	result := readConcScope(t, j, equipment.ConcServices)
	if result.Cost.Commands != 1 || j.peer.Commands.Load()-before != 1 || len(result.Rows) != 10 {
		t.Fatalf("one SSH call must return the complete services projection, got %d commands and %d rows",
			result.Cost.Commands, len(result.Rows))
	}
}

func TestConcentratorServicesV7ReadsOnlyVisibleFields(t *testing.T) {
	raw, err := os.ReadFile("../routerssh/deviceparse/testdata/concentrator_services_fields_v7.golden")
	if err != nil {
		t.Fatal(err)
	}
	j := newPPJourney(t, sshfixture.Config{Family: equipment.RouterFamilyV7, Command: func(command string) (string, bool) {
		return string(raw), command == deviceparse.ConcServicesFieldsCommand
	}})
	setConcentratorTestRole(t, j)
	if code := j.store.UpdateEquipment(context.Background(), j.client.profile, func(state *equipment.State) equipment.Code {
		for i := range state.Devices {
			if state.Devices[i].ID == j.device {
				state.Devices[i].Result = &equipment.Observation{Family: equipment.RouterFamilyV7, Version: "7.14.3"}
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
	result := readConcScope(t, j, equipment.ConcServices)
	if result.Cost.Commands != 1 || len(result.Rows) != 10 || result.Version != "7.14.3" {
		t.Fatalf("unexpected v7 Services result: %d commands, %d rows, version %q", result.Cost.Commands, len(result.Rows), result.Version)
	}
	if fields := result.Rows[1].Conc.Fields; fields["address"] != "192.0.2.0/24,2001:db8::/64" || fields["vrf"] != "main" {
		t.Fatal("the visible service fields were not preserved")
	}
	if fields := result.Rows[6].Conc.Fields; fields["authenticate"] != "yes" || fields["enabled"] != "yes" {
		t.Fatal("the bandwidth server flags must match the separate read")
	}
}
