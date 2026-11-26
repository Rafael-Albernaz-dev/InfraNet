package deviceparse_test

// Aceite L-CONC-B1 (usuário, 25/11): RADIUS e SNMP lidos por inteiro, porque o v6
// recusa a projeção (sonda L-CONC-B-SONDA); o segredo do RADIUS e a community de trap
// nunca saem do adaptador. Catálogo só de leitura, sem consulta à internet.
// Escrito por Claude; não editar.

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

const segredoRadius = "Segredo-Aceite-91"
const communityTrap = "Community-Aceite-37"

const radiusV6 = `Flags: X - disabled 
 0   ;;; radius principal
     service=ppp called-id="" domain="" address=192.0.2.10 secret="` + segredoRadius + `" 
     authentication-port=1812 accounting-port=1813 timeout=300ms accounting-backup=no 
     realm="" src-address=0.0.0.0 

 1 X service=ppp,login called-id="" domain="" address=192.0.2.11 secret="` + segredoRadius + `" 
     authentication-port=1645 accounting-port=1646 timeout=1s accounting-backup=no 
     realm="" src-address=0.0.0.0 
`

const radiusV7 = `Flags: X - disabled 
 0   service=ppp called-id="" domain="" address=192.0.2.20 protocol=udp secret="` + segredoRadius + `" 
     authentication-port=1812 accounting-port=1813 timeout=300ms accounting-backup=no 
     vrf=main realm="" src-address=0.0.0.0 certificate=none require-message-auth=no 
`

const snmpV6 = `                   enabled: yes
                   contact: noc
                  location: torre
                 engine-id: 
               trap-target: 192.0.2.30
            trap-community: ` + communityTrap + `
              trap-version: 2
           trap-generators: temp-exception
`

func semVazamento(t *testing.T, got any, proibidos ...string) string {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("resultado precisa virar JSON para o IPC: %v", err)
	}
	for _, p := range proibidos {
		if strings.Contains(string(raw), p) {
			t.Fatalf("valor sensível saiu do adaptador: %s", raw)
		}
	}
	return string(raw)
}

func TestConcInventoryRadiusV6DropsSecretKeepsServers(t *testing.T) {
	got, code := deviceparse.ParseRadiusServers(radiusV6)
	if code != equipment.OK || len(got) != 2 {
		t.Fatalf("v6 com 2 servidores deveria ler os 2: code=%s n=%d", code, len(got))
	}
	raw := semVazamento(t, got, segredoRadius, "secret")
	for _, want := range []string{"192.0.2.10", "1812", "1813", "1645", "radius principal"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("faltou %q na leitura do RADIUS v6: %s", want, raw)
		}
	}
}

func TestConcInventoryRadiusV7DropsSecret(t *testing.T) {
	got, code := deviceparse.ParseRadiusServers(radiusV7)
	if code != equipment.OK || len(got) != 1 {
		t.Fatalf("v7 com 1 servidor deveria ler 1: code=%s n=%d", code, len(got))
	}
	semVazamento(t, got, segredoRadius, "secret")
}

func TestConcInventorySNMPDropsTrapCommunity(t *testing.T) {
	got, code := deviceparse.ParseSNMPSettings(snmpV6)
	if code != equipment.OK {
		t.Fatalf("SNMP v6 deveria ler: %s", code)
	}
	raw := semVazamento(t, got, communityTrap, "community")
	if !strings.Contains(raw, "192.0.2.30") {
		t.Fatalf("trap-target precisa aparecer: %s", raw)
	}
}

func TestConcInventoryCatalogIsReadOnly(t *testing.T) {
	writes := regexp.MustCompile(`(?i)(?:^|[ /:;{}])(set|add|remove|reboot|export|enable|disable)(?:$|[ /:;{}])`)
	commands := deviceparse.ConcInventoryCommands()
	if len(commands) == 0 {
		t.Fatal("catálogo da L-CONC-B1 vazio")
	}
	for name, command := range commands {
		if writes.MatchString(command) || strings.Contains(command, "check-for-updates") {
			t.Errorf("%s não é só leitura ou sai para a internet: %s", name, command)
		}
	}
}
