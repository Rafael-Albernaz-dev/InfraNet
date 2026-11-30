package access

// Aceite L-COLETOR-1 (Claude, 30/11). Grill DRS-COLETOR §12:
// a conta existente vira Administrador; técnico entra por convite de uso único
// (24 h) que registra a chave do computador; Administrador redefine senha
// (provisória obriga trocar), desliga e religa pessoa e computador; desligar
// revoga na hora; sair de um usuário não derruba os outros.

import (
	"context"
	"testing"
	"time"
)

const (
	coletorAdminPass = "old fixture"
	coletorTecPass   = "tecnico fixture"
	coletorTecName   = "tecnico-05"
	coletorTecKey    = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIColetorAceite pc-0005"
)

func coletorCtx() context.Context { return context.Background() }

func coletorFixture(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	svc, st, _, now := resetFixture()
	st.state.Grants = nil
	svc.sessions = map[string]session{}
	return svc, now
}

func coletorLogin(t *testing.T, svc *Service, owner, name, pass string) View {
	t.Helper()
	v, c := svc.Handle(coletorCtx(), 1000, Command{
		Op: "access.login", Owner: owner, Name: name, Password: pass, Remember: true,
	})
	if c != OK || v.Session == "" {
		t.Fatalf("login %s: %s", name, c)
	}
	return v
}

func coletorAs(owner string, v View, q Command) Command {
	q.Owner, q.Session, q.Profile, q.Activation = owner, v.Session, v.Profile, v.Activation
	return q
}

func coletorSnapshot(svc *Service, owner string, v View) Code {
	_, c := svc.Handle(coletorCtx(), 1000, coletorAs(owner, v, Command{Op: "access.snapshot"}))
	return c
}

func coletorInvite(t *testing.T, svc *Service, admin View) string {
	t.Helper()
	v, c := svc.Handle(coletorCtx(), 1000, coletorAs("admin", admin, Command{
		Op: "access.user-invite", Name: coletorTecName, Role: "technician",
	}))
	if c != OK || v.Invite == "" {
		t.Fatalf("convite: %s", c)
	}
	return v.Invite
}

func coletorRedeem(svc *Service, code string) (View, Code) {
	return svc.Handle(coletorCtx(), 1000, Command{
		Op: "access.invite-redeem", Owner: "pc-0005", Invite: code,
		Password: coletorTecPass, MachineKey: coletorTecKey, Machine: "PC-0005",
	})
}

func coletorWithTech(t *testing.T) (*Service, View, View, *time.Time) {
	t.Helper()
	svc, now := coletorFixture(t)
	admin := coletorLogin(t, svc, "admin", "old", coletorAdminPass)
	tec, c := coletorRedeem(svc, coletorInvite(t, svc, admin))
	if c != OK || tec.Session == "" {
		t.Fatalf("resgatar convite: %s", c)
	}
	return svc, admin, tec, now
}

func coletorAdminOp(svc *Service, admin View, op, user string) (View, Code) {
	return svc.Handle(coletorCtx(), 1000, coletorAs("admin", admin, Command{Op: op, User: user}))
}

func coletorHasKey(t *testing.T, svc *Service, key string) bool {
	t.Helper()
	keys, c := svc.MachineKeys(coletorCtx())
	if c != OK {
		t.Fatalf("chaves: %s", c)
	}
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}

func TestColetorContaExistenteViraAdministrador(t *testing.T) {
	svc, _ := coletorFixture(t)
	v := coletorLogin(t, svc, "admin", "old", coletorAdminPass)
	if v.Role != "admin" {
		t.Fatalf("conta migrada com papel %q, esperado admin", v.Role)
	}
}

func TestColetorConviteCriaTecnicoComChaveDoComputador(t *testing.T) {
	svc, _, tec, _ := coletorWithTech(t)
	if tec.Name != coletorTecName || tec.Role != "technician" {
		t.Fatalf("convite entrou como %q/%q", tec.Name, tec.Role)
	}
	if !coletorHasKey(t, svc, coletorTecKey) {
		t.Fatal("chave do computador não foi registrada no resgate")
	}
	coletorLogin(t, svc, "pc-0005b", coletorTecName, coletorTecPass)
}

func TestColetorConviteValeUmaVez(t *testing.T) {
	svc, now := coletorFixture(t)
	admin := coletorLogin(t, svc, "admin", "old", coletorAdminPass)
	code := coletorInvite(t, svc, admin)
	if _, c := coletorRedeem(svc, code); c != OK {
		t.Fatalf("primeiro uso: %s", c)
	}
	*now = now.Add(time.Minute)
	if _, c := coletorRedeem(svc, code); c == OK {
		t.Fatal("convite aceitou segundo uso")
	}
}

func TestColetorConviteVenceEm24Horas(t *testing.T) {
	svc, now := coletorFixture(t)
	admin := coletorLogin(t, svc, "admin", "old", coletorAdminPass)
	code := coletorInvite(t, svc, admin)
	*now = now.Add(24*time.Hour + time.Minute)
	if _, c := coletorRedeem(svc, code); c == OK {
		t.Fatal("convite vencido foi aceito")
	}
}

func TestColetorTecnicoNaoAdministra(t *testing.T) {
	svc, _, tec, _ := coletorWithTech(t)
	v, c := svc.Handle(coletorCtx(), 1000, coletorAs("pc-0005", tec, Command{
		Op: "access.user-invite", Name: "intruso", Role: "admin",
	}))
	if c == OK || v.Invite != "" {
		t.Fatal("técnico conseguiu criar convite")
	}
	if _, c := coletorAdminOp(svc, tec, "access.user-disable", "old"); c == OK {
		t.Fatal("técnico conseguiu desligar o Administrador")
	}
}

func TestColetorSenhaProvisoriaObrigaTrocar(t *testing.T) {
	svc, admin, _, _ := coletorWithTech(t)
	r, c := coletorAdminOp(svc, admin, "access.user-reset", coletorTecName)
	if c != OK || r.Provisional == "" {
		t.Fatalf("redefinir: %s", c)
	}
	tec := coletorLogin(t, svc, "pc-0005", coletorTecName, r.Provisional)
	if !tec.MustChangePassword {
		t.Fatal("senha provisória não pediu troca")
	}
	if c := coletorSnapshot(svc, "pc-0005", tec); c == OK {
		t.Fatal("senha provisória abriu o app sem trocar")
	}
	_, c = svc.Handle(coletorCtx(), 1000, coletorAs("pc-0005", tec, Command{
		Op: "access.change-password", CurrentPassword: r.Provisional, Password: "tecnico nova senha",
	}))
	if c != OK {
		t.Fatalf("trocar provisória: %s", c)
	}
	coletorLogin(t, svc, "pc-0005c", coletorTecName, "tecnico nova senha")
}

func TestColetorDesligarRevogaNaHoraEReligarVolta(t *testing.T) {
	svc, admin, tec, _ := coletorWithTech(t)
	if _, c := coletorAdminOp(svc, admin, "access.user-disable", coletorTecName); c != OK {
		t.Fatalf("desligar: %s", c)
	}
	if c := coletorSnapshot(svc, "pc-0005", tec); c != Unauthorized {
		t.Fatalf("sessão do desligado continuou: %s", c)
	}
	if _, c := svc.Handle(coletorCtx(), 1000, Command{Op: "access.resume", Owner: "pc-0005", Grant: tec.Grant}); c == OK {
		t.Fatal("login lembrado do desligado continuou")
	}
	if coletorHasKey(t, svc, coletorTecKey) {
		t.Fatal("computador do desligado manteve a chave")
	}
	if _, c := coletorAdminOp(svc, admin, "access.user-enable", coletorTecName); c != OK {
		t.Fatalf("religar: %s", c)
	}
	coletorLogin(t, svc, "pc-0005", coletorTecName, coletorTecPass)
}

func TestColetorUltimoAdministradorNaoSeDesliga(t *testing.T) {
	svc, now := coletorFixture(t)
	admin := coletorLogin(t, svc, "admin", "old", coletorAdminPass)
	*now = now.Add(time.Second)
	if _, c := coletorAdminOp(svc, admin, "access.user-disable", "old"); c == OK {
		t.Fatal("o único Administrador se desligou")
	}
}

func TestColetorDesligarComputadorApagaSoAChave(t *testing.T) {
	svc, admin, _, _ := coletorWithTech(t)
	_, c := svc.Handle(coletorCtx(), 1000, coletorAs("admin", admin, Command{
		Op: "access.machine-revoke", Machine: "PC-0005",
	}))
	if c != OK {
		t.Fatalf("desligar computador: %s", c)
	}
	if coletorHasKey(t, svc, coletorTecKey) {
		t.Fatal("chave do computador desligado continuou valendo")
	}
	coletorLogin(t, svc, "outro-pc", coletorTecName, coletorTecPass)
}

func TestColetorSairNaoDerrubaOutroUsuario(t *testing.T) {
	svc, admin, tec, _ := coletorWithTech(t)
	if _, c := svc.Handle(coletorCtx(), 1000, coletorAs("pc-0005", tec, Command{Op: "access.logout"})); c != OK {
		t.Fatalf("sair: %s", c)
	}
	if c := coletorSnapshot(svc, "admin", admin); c != OK {
		t.Fatalf("técnico saiu e derrubou o Administrador: %s", c)
	}
}
