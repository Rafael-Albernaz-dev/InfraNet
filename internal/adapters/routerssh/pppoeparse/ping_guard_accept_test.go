package pppoeparse

import (
	"strings"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-PPP-2 (Claude, 18/11): o ping vale com observação de até 60 s
// e confere só, no instante do ping, que o IP ainda é deste login.
func aceitePingTarget(t *testing.T, family string, age time.Duration) *equipment.PPPingTarget {
	t.Helper()
	o, c := ParsePPPoE("H\t1\t1\t" + family + ".14.3\t2d1h1s\n" +
		"R\t*1\t1\tlab-user\t198.51.100.1\t02:00:00:00:00:01\t1h1s\nZ\t1\tcomplete\t2d1h1s\n")
	if c != equipment.OK {
		t.Fatal("observação de teste")
	}
	return &equipment.PPPingTarget{Observation: *o, Row: o.Rows[0],
		Age: equipment.PPInterval{Known: true, Max: int64(age)}, Prepared: time.Now()}
}

func TestAceitePingWindowWithSixtySecondObservation(t *testing.T) {
	for _, family := range []string{"6", "7"} {
		cmd, ok := BuildPingWindowCommand(aceitePingTarget(t, family, 59*time.Second))
		if !ok {
			t.Fatalf("v%s: observação de 59 s recusada", family)
		}
		if !strings.Contains(cmd, "/ping address=198.51.100.1") {
			t.Fatalf("v%s: sem /ping para o IP da sessão", family)
		}
	}
}

func TestAceitePingGuardIsLoginAndAddressOnly(t *testing.T) {
	cmd, ok := BuildPingWindowCommand(aceitePingTarget(t, "7", time.Second))
	if !ok {
		t.Fatal("alvo recusado")
	}
	if strings.Contains(cmd, "/system resource get uptime") {
		t.Fatal("trava de uptime do roteador ainda presente")
	}
	if !strings.Contains(cmd, "count-only where name=") || !strings.Contains(cmd, "address=198.51.100.1") {
		t.Fatal("falta conferir login e IP no instante do ping")
	}
	for _, verb := range []string{" set ", " remove", " add ", " disable", " enable"} {
		if strings.Contains(cmd, verb) {
			t.Fatalf("comando de escrita no ping: %q", verb)
		}
	}
}
