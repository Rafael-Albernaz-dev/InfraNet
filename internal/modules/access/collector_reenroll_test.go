package access

import (
	"testing"
)

func TestRevokedMachineRequiresFreshInvitationAndKey(t *testing.T) {
	svc, admin, _, _ := coletorWithTech(t)
	st, c := svc.store.Read(coletorCtx())
	if c != OK || len(st.Machines) != 1 {
		t.Fatal("initial machine missing")
	}
	oldID := st.Machines[0].ID
	q := coletorAs("admin", admin, Command{Op: "access.machine-revoke", Machine: oldID})
	if _, c := svc.Handle(coletorCtx(), 1000, q); c != OK || coletorHasKey(t, svc, coletorTecKey) {
		t.Fatal("revoked machine still authorized")
	}
	invite, c := coletorAdminOp(svc, admin, "access.invite-renew", coletorTecName)
	if c != OK || invite.Invite == "" {
		t.Fatalf("fresh invitation: %s", c)
	}
	redeem := checkMachineReenrollmentPrerequisites(t, svc, invite.Invite)
	who, c := svc.Handle(coletorCtx(), 1000, redeem)
	if c != OK || who.Name != coletorTecName || who.Role != RoleTechnician {
		t.Fatalf("reenrollment: %s", c)
	}
	st, c = svc.store.Read(coletorCtx())
	if c != OK || len(st.Machines) != 1 || st.Machines[0].ID == oldID || st.Machines[0].Key != redeem.MachineKey {
		t.Fatal("reenrollment did not replace both machine identity and key")
	}
	checkMachineReenrollmentReplay(t, svc, oldID, redeem)
}

func checkMachineReenrollmentPrerequisites(t *testing.T, svc *Service, code string) Command {
	t.Helper()
	if _, c := coletorRedeem(svc, code); c != Conflict {
		t.Fatalf("revoked key: %s", c)
	}
	const newKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDifferentKey pc-0005"
	redeem := Command{Op: "access.invite-redeem", Owner: "pc-0005", Invite: code,
		Password: "incorrect password", MachineKey: newKey, Machine: "PC-0005"}
	if _, c := svc.Handle(coletorCtx(), 1000, redeem); c != InviteUnavailable {
		t.Fatalf("existing user password not required: %s", c)
	}
	redeem.Password = coletorTecPass
	return redeem
}

func checkMachineReenrollmentReplay(t *testing.T, svc *Service, oldID string, redeem Command) {
	t.Helper()
	if _, c := svc.Handle(coletorCtx(), 1000, redeem); c != InviteUnavailable {
		t.Fatalf("reenrollment code accepted twice: %s", c)
	}
	login := Command{Op: "access.login", Owner: "old-machine", MachineID: oldID,
		Name: coletorTecName, Password: coletorTecPass}
	if _, c := svc.Handle(coletorCtx(), 1000, login); c == OK {
		t.Fatal("old machine identity could log in")
	}
}
