package cfgbackup_test

// Aceite L-CONC-A (Claude, 18/11): concentrador RouterOS 7 tem cópia de
// configuração igual ao 6. Formato vem da versão lida, não só da família v6.

import (
	"testing"

	"infradesktop/internal/modules/cfgbackup"
	"infradesktop/internal/modules/equipment"
)

func aceiteConcDevice(family, version string) equipment.Device {
	return equipment.Device{Result: &equipment.Observation{Family: family, Version: version}}
}

func TestAceiteFormatForRouterOS7Concentrator(t *testing.T) {
	if got := cfgbackup.FormatFor(aceiteConcDevice(equipment.RouterFamilyV7, "7.14.3")); got != cfgbackup.RSC {
		t.Fatalf("RouterOS 7.14.3: formato %q, esperado RSC", got)
	}
}

func TestAceiteFormatForKeepsRouterOS6AndRejectsUnknown(t *testing.T) {
	if got := cfgbackup.FormatFor(aceiteConcDevice(equipment.RouterFamilyV6, "6.49.10")); got != cfgbackup.RSC {
		t.Fatalf("RouterOS 6.49.10: formato %q, esperado RSC", got)
	}
	if got := cfgbackup.FormatFor(aceiteConcDevice("", "")); got != "" {
		t.Fatalf("sem leitura: formato %q, esperado vazio", got)
	}
}
