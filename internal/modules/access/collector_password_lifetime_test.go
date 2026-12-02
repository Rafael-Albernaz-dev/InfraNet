package access

import (
	"testing"
	"time"
)

func TestRememberedGrantCannotResumeAtExpiry(t *testing.T) {
	svc, now := coletorFixture(t)
	if c := svc.store.Update(coletorCtx(), func(st *State) Code {
		st.Machines = []Machine{{ID: "fixture-machine"}}
		return OK
	}); c != OK {
		t.Fatal(c)
	}
	login, c := svc.Handle(coletorCtx(), 1000, Command{Op: "access.login", Owner: "first-owner",
		MachineID: "fixture-machine", Name: "old", Password: coletorAdminPass, Remember: true})
	if c != OK || login.Grant == "" {
		t.Fatal("remembered login did not issue a grant")
	}
	resume := Command{Op: "access.resume", Owner: "second-owner", MachineID: "fixture-machine", Grant: login.Grant}
	*now = now.Add(GrantTTL - time.Second)
	if _, c := svc.Handle(coletorCtx(), 1000, resume); c != OK {
		t.Fatalf("valid grant: %s", c)
	}
	*now = now.Add(time.Second)
	if _, c := svc.Handle(coletorCtx(), 1000, resume); c != Unauthorized {
		t.Fatalf("expired grant: %s", c)
	}
}

func TestProvisionalPasswordOnlyAuthorizesOneCompletion(t *testing.T) {
	svc, admin, _, now := coletorWithTech(t)
	reset, c := coletorAdminOp(svc, admin, "access.user-reset", coletorTecName)
	if c != OK {
		t.Fatal(c)
	}
	first := coletorLogin(t, svc, "first-owner", coletorTecName, reset.Provisional)
	second := coletorLogin(t, svc, "second-owner", coletorTecName, reset.Provisional)
	if first.Grant != "" || second.Grant != "" {
		t.Error("temporary logins issued reusable grants")
	}
	done, c := svc.Handle(coletorCtx(), 1000, coletorAs("first-owner", first, Command{
		Op: "access.finish-provisional", Password: "fixture permanent password",
	}))
	if c != OK || done.Session == "" || done.Session == first.Session || !done.Authenticated {
		t.Fatalf("completion did not rotate session: %s", c)
	}
	if c := coletorSnapshot(svc, "second-owner", second); c != Unauthorized {
		t.Error("other temporary session became authorized")
	}
	if c := coletorSnapshot(svc, "first-owner", done); c != OK {
		t.Fatal("completing computer did not retain access")
	}
	reset, c = coletorAdminOp(svc, admin, "access.user-reset", coletorTecName)
	if c != OK {
		t.Fatal(c)
	}
	*now = now.Add(24 * time.Hour)
	if _, c = svc.Handle(coletorCtx(), 1000, Command{
		Op: "access.login", Owner: "expired", Name: coletorTecName, Password: reset.Provisional,
	}); c != Unauthorized {
		t.Errorf("expired provisional password was accepted: %s", c)
	}
}

func TestCollectorLimitsMachineWithoutBlockingAnotherComputer(t *testing.T) {
	svc, _ := coletorFixture(t)
	if c := svc.store.Update(coletorCtx(), func(st *State) Code {
		st.Machines = []Machine{{ID: "first"}, {ID: "second"}}
		return OK
	}); c != OK {
		t.Fatal(c)
	}
	q := Command{Op: "access.login", Owner: "first-owner", MachineID: "first", Name: "old", Password: "fixture wrong"}
	for range 5 {
		if _, c := svc.Handle(coletorCtx(), 1000, q); c != Unauthorized {
			t.Fatal(c)
		}
	}
	if _, c := svc.Handle(coletorCtx(), 1000, q); c != Limited {
		t.Fatalf("machine limit did not apply: %s", c)
	}
	q.Owner, q.MachineID, q.Password = "second-owner", "second", coletorAdminPass
	if _, c := svc.Handle(coletorCtx(), 1000, q); c != OK {
		t.Fatalf("another computer could not sign in: %s", c)
	}
}

func TestCollectorLogoutRevokesOnlyThisComputersGrant(t *testing.T) {
	svc, _ := coletorFixture(t)
	if c := svc.store.Update(coletorCtx(), func(st *State) Code {
		st.Machines = []Machine{{ID: "first"}, {ID: "second"}}
		return OK
	}); c != OK {
		t.Fatal(c)
	}
	login := func(machine string) View {
		t.Helper()
		v, c := svc.Handle(coletorCtx(), 1000, Command{
			Op: "access.login", Owner: machine, MachineID: machine, Name: "old", Password: coletorAdminPass, Remember: true,
		})
		if c != OK {
			t.Fatal(c)
		}
		return v
	}
	first, second := login("first"), login("second")
	if _, c := svc.Handle(coletorCtx(), 1000, Command{Op: CollectorForgetMachine, MachineID: "first"}); c != OK {
		t.Fatal(c)
	}
	if _, c := svc.Handle(coletorCtx(), 1000, Command{
		Op: "access.resume", Grant: first.Grant, Owner: "first", MachineID: "first",
	}); c != Unauthorized {
		t.Fatal("signed-out computer resumed its grant")
	}
	if _, c := svc.Handle(coletorCtx(), 1000, Command{
		Op: "access.resume", Grant: second.Grant, Owner: "second", MachineID: "second",
	}); c != OK {
		t.Fatalf("grant on another computer was revoked: %s", c)
	}
}
