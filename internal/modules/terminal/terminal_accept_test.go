package terminal

import (
	"strings"
	"testing"
)

// Aceite L11 Terminal (Claude, 27/11). Não editar. Copiar para internal/modules/terminal/.
// T9: agente (MCP) roda só leitura; o que altera é bloqueado no daemon e fica para o humano no terminal.
// T4: histórico grava só o que importa, sempre com segredo mascarado; nunca a saída.

func TestAceiteAgenteRouterOSLeituraLiberada(t *testing.T) {
	for _, line := range []string{
		"/system resource print",
		"/interface print detail without-paging",
		"/ip address print where interface=ether1",
		"/interface ethernet monitor sfp-sfpplus1 once",
		"/ping 192.0.2.1 count=4",
		"/log print",
	} {
		if !AgentAllowed(RouterOS, line) {
			t.Errorf("leitura deve passar: %q", line)
		}
	}
}

func TestAceiteAgenteRouterOSAlteracaoBloqueada(t *testing.T) {
	for _, line := range []string{
		"/ip address add address=192.0.2.9/24 interface=ether1",
		"/ip firewall filter remove 0",
		"/interface disable ether2",
		"/user set admin password=x",
		"/system reboot",
		"/system reset-configuration",
		"/system package update install",
		"/system script run backup",
		"/import file=x.rsc",
		"/export",
		"/tool fetch url=http://192.0.2.1/x",
		"/ip address print file=enderecos",
		"/ping 192.0.2.1",
		"/interface ethernet monitor sfp-sfpplus1",
		"/system resource print; /system reboot",
		":put [/system reboot]",
		"",
	} {
		if AgentAllowed(RouterOS, line) {
			t.Errorf("deve ser bloqueado para agente: %q", line)
		}
	}
}

func TestAceiteAgenteShellLeituraLiberada(t *testing.T) {
	for _, line := range []string{
		"uptime", "mca-status", "wstalist", "ifconfig", "iwconfig ath0",
		"cat /proc/meminfo", "ping -c 4 192.0.2.1", "iwconfig ath0 | grep -i signal",
	} {
		if !AgentAllowed(Shell, line) {
			t.Errorf("leitura de shell deve passar: %q", line)
		}
	}
}

func TestAceiteAgenteShellAlteracaoBloqueada(t *testing.T) {
	for _, line := range []string{
		"reboot", "rm -rf /tmp/x", "cfgmtd -w -p /etc/", "echo x > /tmp/system.cfg",
		"ping 192.0.2.1", "uptime; reboot", "cat /proc/meminfo && reboot", "uptime `reboot`",
		"uptime $(reboot)", "ifconfig ath0 down", "iwconfig ath0 essid rede-1", "uptime | sh",
	} {
		if AgentAllowed(Shell, line) {
			t.Errorf("deve ser bloqueado para agente: %q", line)
		}
	}
}

func TestAceiteHistoricoRouterOSSoAlteracaoComSegredoMascarado(t *testing.T) {
	if _, ok := HistoryLine(RouterOS, "/system resource print"); ok {
		t.Fatal("leitura não entra no histórico do RouterOS")
	}
	got, ok := HistoryLine(RouterOS, "/user set admin password=abc123 comment=troca")
	if !ok || strings.Contains(got, "abc123") || !strings.Contains(got, "/user set admin") || !strings.Contains(got, "comment=troca") {
		t.Fatalf("alteração entra com senha mascarada: %q %v", got, ok)
	}
	for _, line := range []string{"/system reboot", "/ip address add address=192.0.2.9/24 interface=ether1"} {
		if got, ok := HistoryLine(RouterOS, line); !ok || got != line {
			t.Errorf("alteração sem segredo entra igual: %q -> %q %v", line, got, ok)
		}
	}
	got, _ = HistoryLine(RouterOS, `/ppp secret add name=cliente-0001 password="a b\"c"`)
	if strings.Contains(got, "a b") || strings.Contains(got, `\"c`) {
		t.Fatalf("senha entre aspas mascarada inteira: %q", got)
	}
}

func TestAceiteHistoricoShellTodaLinhaMascarada(t *testing.T) {
	if got, ok := HistoryLine(Shell, "uptime"); !ok || got != "uptime" {
		t.Fatalf("shell grava toda linha: %q %v", got, ok)
	}
	got, ok := HistoryLine(Shell, `echo "wlan.1.security.psk=segredo123" >> /tmp/system.cfg`)
	if !ok || strings.Contains(got, "segredo123") {
		t.Fatalf("segredo do shell mascarado: %q", got)
	}
}

func TestAceiteSaidaParaAgenteMascarada(t *testing.T) {
	out := MaskOutput("name=\"pppoe-out1\" user=\"leitura\" password=\"s3nh4\"\n" +
		"authentication-key=k3y wpa2-pre-shared-key=\"psk-1\"\n" +
		"users.1.password=abc\nsnmp.community=publico9\n")
	for _, secret := range []string{"s3nh4", "k3y", "psk-1", "users.1.password=abc", "publico9"} {
		if strings.Contains(out, secret) {
			t.Errorf("saída ao agente vazou %q: %q", secret, out)
		}
	}
	if !strings.Contains(out, "pppoe-out1") || !strings.Contains(out, "leitura") {
		t.Fatalf("o que não é segredo continua: %q", out)
	}
}
