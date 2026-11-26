package access

// Aceite L-ACESSO-CONTINUO (Claude, 26/11). Grill GRILL-ACESSO-CONTINUO:
// A1-2 trocar a senha não derruba janelas abertas nem o "Lembrar";
// A2-1 "Lembrar" marcado nunca vence; desmarcado, a janela aberta não vence
// e só pede senha ao fechar e reabrir; só "Sair" (e trocar de conta) revoga.

import (
	"context"
	"testing"
	"time"
)

const continuousYear = 400 * 24 * time.Hour

func continuousFixture(t *testing.T) (*Service, *resetStore, *time.Time) {
	t.Helper()
	svc, st, _, now := resetFixture()
	st.state.Grants = nil
	svc.sessions = map[string]session{}
	return svc, st, now
}

func continuousLogin(t *testing.T, svc *Service, owner string, remember bool) View {
	t.Helper()
	v, c := svc.Handle(context.Background(), 1000, Command{
		Op: "access.login", Owner: owner, Name: "old", Password: "old fixture", Remember: remember,
	})
	if c != OK || v.Session == "" || remember != (v.Grant != "") {
		t.Fatalf("login %s: code %s session %q grant %v", owner, c, v.Session, v.Grant != "")
	}
	return v
}

func continuousSnapshot(svc *Service, owner, sessionID string) Code {
	_, c := svc.Handle(context.Background(), 1000, Command{
		Op: "access.snapshot", Owner: owner, Session: sessionID, Profile: "company", Activation: "activation",
	})
	return c
}

func continuousResume(svc *Service, owner, grant string) Code {
	_, c := svc.Handle(context.Background(), 1000, Command{Op: "access.resume", Owner: owner, Grant: grant})
	return c
}

func alive(string) bool  { return true }
func closed(string) bool { return false }

func TestAcessoContinuoLembrarNuncaVence(t *testing.T) {
	svc, _, now := continuousFixture(t)
	v := continuousLogin(t, svc, "window", true)
	*now = now.Add(continuousYear)
	svc.Reap(alive)
	if c := continuousSnapshot(svc, "window", v.Session); c != OK {
		t.Fatalf("janela aberta há 400 dias perdeu a sessão: %s", c)
	}
	if c := continuousResume(svc, "reopened", v.Grant); c != OK {
		t.Fatalf("Lembrar venceu depois de 400 dias: %s", c)
	}
}

func TestAcessoContinuoSemLembrarSoPedeSenhaAoReabrir(t *testing.T) {
	svc, _, now := continuousFixture(t)
	v := continuousLogin(t, svc, "window", false)
	*now = now.Add(13 * time.Hour)
	svc.Reap(alive)
	if c := continuousSnapshot(svc, "window", v.Session); c != OK {
		t.Fatalf("janela aberta venceu em 13 h sem Lembrar: %s", c)
	}
	svc.Reap(closed)
	if c := continuousSnapshot(svc, "window", v.Session); c != Unauthorized {
		t.Fatalf("janela fechada sem Lembrar continuou valendo: %s", c)
	}
}

func TestAcessoContinuoTrocarSenhaMantemJanelasELembrar(t *testing.T) {
	svc, st, now := continuousFixture(t)
	one := continuousLogin(t, svc, "one", true)
	two := continuousLogin(t, svc, "two", true)
	_, c := svc.Handle(context.Background(), 1000, Command{
		Op: "access.change-password", Owner: "one", Session: one.Session, Profile: "company",
		Activation: "activation", CurrentPassword: "old fixture", Password: "new fixture",
	})
	if c != OK || !svc.crypto.Verify("new fixture", st.state.Account.Password) {
		t.Fatalf("troca de senha falhou: %s", c)
	}
	if c := continuousSnapshot(svc, "two", two.Session); c != OK {
		t.Fatalf("a outra janela caiu na hora da troca de senha: %s", c)
	}
	*now = now.Add(continuousYear)
	svc.Reap(alive)
	for _, w := range []struct{ owner, session string }{{"one", one.Session}, {"two", two.Session}} {
		if c := continuousSnapshot(svc, w.owner, w.session); c != OK {
			t.Fatalf("janela %s caiu depois da troca de senha: %s", w.owner, c)
		}
	}
	for i, grant := range []string{one.Grant, two.Grant} {
		if c := continuousResume(svc, "reopened", grant); c != OK {
			t.Fatalf("Lembrar %d revogado pela troca de senha: %s", i+1, c)
		}
	}
}

func TestAcessoContinuoSairRevogaTudo(t *testing.T) {
	svc, _, _ := continuousFixture(t)
	one := continuousLogin(t, svc, "one", true)
	two := continuousLogin(t, svc, "two", true)
	_, c := svc.Handle(context.Background(), 1000, Command{
		Op: "access.logout", Owner: "one", Session: one.Session, Profile: "company", Activation: "activation",
	})
	if c != OK {
		t.Fatalf("Sair falhou: %s", c)
	}
	if c := continuousSnapshot(svc, "two", two.Session); c != Unauthorized {
		t.Fatalf("outra janela continuou depois de Sair: %s", c)
	}
	for i, grant := range []string{one.Grant, two.Grant} {
		if c := continuousResume(svc, "reopened", grant); c != Unauthorized {
			t.Fatalf("Lembrar %d sobreviveu ao Sair: %s", i+1, c)
		}
	}
}
