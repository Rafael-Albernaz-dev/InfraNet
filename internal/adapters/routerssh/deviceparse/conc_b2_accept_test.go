package deviceparse_test

// Aceite L-CONC-B2 (usuário, 26/11): Saúde é complementar e neutra — todo sensor que o
// roteador informa vira linha (ventoinhas e fontes do CCR inclusive); modelo sem sensor
// dá lista vazia, nunca erro. A chave SSH nunca sai do adaptador. Catálogo da B2 só de
// leitura, sem desfazer/refazer nem licença renovada. Escrito por Claude; não editar.

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
)

const chaveSSH = "AAAAB3NzaC1yc2EAAAADAQABAAABAQ-Aceite-B2-55"

// CCR com RouterOS 6: `/system health print` (formato chave: valor). Sensores fora da
// lista fixa da B1 (fan3/fan4, consumo, PoE) precisam aparecer.
const saudeV6CCR = `            voltage: 24.1V
        temperature: 41C
    cpu-temperature: 52C
         fan1-speed: 3980RPM
         fan2-speed: 4010RPM
         fan3-speed: 0RPM
         fan4-speed: 3950RPM
         psu1-state: ok
         psu2-state: fail
  power-consumption: 38.0W
`

// CCR com RouterOS 7: `/system health print detail without-paging`. O tipo da fonte vem vazio.
const saudeV7CCR = ` 0 name="cpu-temperature" value=52 type="C"
 1 name="board-temperature1" value=38 type="C"
 2 name="fan1-speed" value=3980 type="RPM"
 3 name="fan2-speed" value=4010 type="RPM"
 4 name="fan3-speed" value=0 type="RPM"
 5 name="fan4-speed" value=3950 type="RPM"
 6 name="psu1-state" value=ok type=""
 7 name="psu2-state" value=fail type=""
 8 name="power-consumption" value=38.0 type="W"
`

const chavesV7 = ` 0 user=admin key-type=rsa bits=4096 key="` + chaveSSH + `" comment="notebook-noc"
 1 user=backup key-type=ed25519 bits=256 key="` + chaveSSH + `" comment="servidor de copia"
`

func sensores(t *testing.T, name, raw string) map[string]string {
	t.Helper()
	rows, code := deviceparse.ParseConcentratorOutput(name, raw, time.Now())
	if code != equipment.OK {
		t.Fatalf("%s deveria ler os sensores: code=%s", name, code)
	}
	got := map[string]string{}
	for _, row := range rows {
		if row.Conc == nil {
			t.Fatalf("%s: linha sem campos: %+v", name, row)
		}
		got[row.Conc.Fields["name"]] = row.Conc.Fields["value"]
	}
	return got
}

func TestConcB2HealthV6KeepsEverySensorTheRouterReports(t *testing.T) {
	got := sensores(t, "health-v6", saudeV6CCR)
	if len(got) != 10 {
		t.Fatalf("v6: os 10 sensores informados precisam virar linha, vieram %d: %v", len(got), got)
	}
	for _, name := range []string{"fan3-speed", "fan4-speed", "power-consumption", "cpu-temperature"} {
		if _, ok := got[name]; !ok {
			t.Fatalf("v6: sensor %s sumiu (lista fixa não serve para CCR): %v", name, got)
		}
	}
	if !strings.Contains(got["psu2-state"], "fail") {
		t.Fatalf("v6: a fonte em falha precisa chegar como falha: %v", got)
	}
}

func TestConcB2HealthV7KeepsFansAndSupplies(t *testing.T) {
	got := sensores(t, "health-v7", saudeV7CCR)
	if len(got) != 9 || got["fan4-speed"] != "3950" || got["psu2-state"] != "fail" || got["psu1-state"] != "ok" {
		t.Fatalf("v7: ventoinhas e fontes precisam vir com o valor do roteador: %v", got)
	}
	if got["fan3-speed"] != "0" {
		t.Fatalf("v7: ventoinha parada é valor 0, não falha inventada: %v", got)
	}
}

func TestConcB2HealthWithoutSensorsIsEmptyNotError(t *testing.T) {
	for _, c := range []struct{ name, raw string }{{"health-v6", ""}, {"health-v6", "\r\n"}, {"health-v7", ""}} {
		rows, code := deviceparse.ParseConcentratorOutput(c.name, c.raw, time.Now())
		if code != equipment.OK || len(rows) != 0 {
			t.Fatalf("%s sem sensor deve ser lista vazia e OK (complementar), veio code=%s n=%d", c.name, code, len(rows))
		}
	}
}

func TestConcB2SSHKeysNeverCarryTheKey(t *testing.T) {
	rows, code := deviceparse.ParseConcentratorOutput("ssh-keys", chavesV7, time.Now())
	if code != equipment.OK || len(rows) != 2 {
		t.Fatalf("chaves SSH: 2 linhas esperadas, code=%s n=%d", code, len(rows))
	}
	raw := semVazamento(t, rows, chaveSSH, `"key":`)
	for _, want := range []string{"admin", "4096", "notebook-noc", "ed25519"} {
		if !strings.Contains(raw, want) {
			t.Fatalf("faltou %q nas chaves SSH: %s", want, raw)
		}
	}
}

func TestConcB2CatalogIsReadOnly(t *testing.T) {
	commands := deviceparse.ConcInventoryCommands()
	for _, name := range []string{"firewall-filter", "firewall-nat", "firewall-mangle", "address-lists", "address-list",
		"dhcp-servers", "dhcp-leases", "dhcp6-bindings", "bridges", "bridge-ports", "bridge-vlans",
		"resource-pci", "resource-usb", "resource-irq", "cpu-profile", "license", "history", "user-groups", "ssh-keys"} {
		if commands[name] == "" {
			t.Errorf("catálogo da L-CONC-B2 sem %q", name)
		}
	}
	verbs := "set|add|remove|reboot|export|enable|disable|undo|redo|renew|update|upgrade"
	writes := regexp.MustCompile(`(?i)(?:^|[ /:;{}])(` + verbs + `)(?:$|[ /:;{}=])`)
	for name, command := range commands {
		if writes.MatchString(command) || strings.Contains(command, "check-for-updates") {
			t.Errorf("%s não é só leitura: %s", name, command)
		}
	}
	if !strings.Contains(commands["cpu-profile"], "duration=") {
		t.Errorf("cpu-profile precisa ter prazo (duration=), senão não termina: %s", commands["cpu-profile"])
	}
	if strings.Contains(commands["history"], "detail") && !strings.Contains(commands["history"], "proplist=") {
		t.Errorf("history detail sem proplist traz os comandos de desfazer/refazer: %s", commands["history"])
	}
}
