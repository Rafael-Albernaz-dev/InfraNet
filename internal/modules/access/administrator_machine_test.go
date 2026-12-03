package access

import "testing"

func TestRevokePreservesAdministratorsLastMachine(t *testing.T) {
	svc, _ := coletorFixture(t)
	if c := svc.store.Update(coletorCtx(), func(st *State) Code {
		st.Machines = []Machine{
			{ID: "admin-pc-1", Key: "fixture-key-1"},
			{ID: "admin-pc-2", Key: "fixture-key-2"},
		}
		return OK
	}); c != OK {
		t.Fatal(c)
	}
	admin := coletorLogin(t, svc, "admin", "old", coletorAdminPass)
	revoke := func(id string) Code {
		_, c := svc.Handle(coletorCtx(), 1000, coletorAs("admin", admin, Command{
			Op: "access.machine-revoke", Machine: id,
		}))
		return c
	}
	if c := revoke("admin-pc-2"); c != OK {
		t.Fatalf("redundant computer could not be revoked: %s", c)
	}
	if c := revoke("admin-pc-1"); c == OK {
		t.Fatal("revoked the administrator's only remaining computer")
	}
	if !coletorHasKey(t, svc, "fixture-key-1") {
		t.Fatal("refused revocation changed authorized keys")
	}
}
