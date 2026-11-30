package access

// Aceite L-COLETOR-1B (Claude, 30/11). Grill GRILL-COLETOR-EMPRESAS-PAUTA:
// o convite (arquivo ou texto colado) leva empresa, servidor:porta, a
// identidade do servidor, o usuário, o código e a validade. O app só aceita
// convite completo e bem formado: sem identidade do servidor, não conecta.

import (
	"strings"
	"testing"
	"time"
)

const ticket1BTexto = "InfraNet · convite\n" +
	"Provedor Alfa Ltda · 192.0.2.10:22\n" +
	"SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw\n" +
	"tecnico-05 · ABCD-EFGH-JKLM\n" +
	"até 2026-12-01T10:15:00Z\n"

func ticket1BEsperado() InviteTicket {
	return InviteTicket{
		Company: "Provedor Alfa Ltda", Host: "192.0.2.10", Port: 22,
		HostKey: "SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw",
		User:    "tecnico-05", Code: "ABCD-EFGH-JKLM",
		Expires: time.Date(2026, 12, 1, 10, 15, 0, 0, time.UTC),
	}
}

func ticket1BIgual(t *testing.T, got, want InviteTicket) {
	t.Helper()
	if got.Company != want.Company || got.Host != want.Host || got.Port != want.Port ||
		got.HostKey != want.HostKey || got.User != want.User || got.Code != want.Code ||
		!got.Expires.Equal(want.Expires) {
		t.Fatalf("convite lido = %+v, esperado %+v", got, want)
	}
}

func TestColetor1BConviteTextoCanonico(t *testing.T) {
	got, c := ParseInviteTicket(ticket1BTexto)
	if c != OK {
		t.Fatalf("convite canônico recusado: %s", c)
	}
	ticket1BIgual(t, got, ticket1BEsperado())
}

func TestColetor1BConviteIdaEVolta(t *testing.T) {
	want := ticket1BEsperado()
	got, c := ParseInviteTicket(FormatInviteTicket(want))
	if c != OK {
		t.Fatalf("convite gerado pelo app recusado: %s", c)
	}
	ticket1BIgual(t, got, want)
}

func TestColetor1BConviteColadoComSujeira(t *testing.T) {
	sujo := "\r\n  " + strings.ReplaceAll(ticket1BTexto, "\n", "\r\n") + "\r\n\r\n"
	got, c := ParseInviteTicket(sujo)
	if c != OK {
		t.Fatalf("convite colado de mensagem (CRLF e espaços) recusado: %s", c)
	}
	ticket1BIgual(t, got, ticket1BEsperado())
}

func TestColetor1BConviteServidorIPv6(t *testing.T) {
	want := ticket1BEsperado()
	want.Host, want.Port = "2001:db8::10", 2222
	got, c := ParseInviteTicket(FormatInviteTicket(want))
	if c != OK {
		t.Fatalf("convite com IPv6 recusado: %s", c)
	}
	ticket1BIgual(t, got, want)
}

func TestColetor1BConviteSemIdentidadeRecusado(t *testing.T) {
	sem := strings.Replace(ticket1BTexto, "SHA256:Q2xhdWRlRXhlbXBsb0ZpbmdlcnByaW50MDAw\n", "", 1)
	if _, c := ParseInviteTicket(sem); c == OK {
		t.Fatal("convite sem identidade do servidor foi aceito")
	}
}

func TestColetor1BConviteMalFormadoRecusado(t *testing.T) {
	casos := []string{
		"",
		strings.Replace(ticket1BTexto, "192.0.2.10:22", "192.0.2.10", 1),
		strings.Replace(ticket1BTexto, "192.0.2.10:22", "192.0.2.10:70000", 1),
		strings.Replace(ticket1BTexto, "SHA256:Q2xh", "MD5:Q2xh", 1),
		strings.Replace(ticket1BTexto, "tecnico-05 · ABCD-EFGH-JKLM", "tecnico-05 · ", 1),
		strings.Replace(ticket1BTexto, "até 2026-12-01T10:15:00Z", "até amanhã", 1),
		strings.Replace(ticket1BTexto, "InfraNet · convite", "Outro · convite", 1),
	}
	for i, texto := range casos {
		if _, c := ParseInviteTicket(texto); c == OK {
			t.Fatalf("caso %d mal formado foi aceito: %q", i, texto)
		}
	}
}
