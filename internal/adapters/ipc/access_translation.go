package ipc

import (
	"infradesktop/internal/modules/access"
	"strings"
)

func isAccessOperation(op string) bool {
	return strings.HasPrefix(op, "access.") || strings.HasPrefix(op, "company.") ||
		op == "preferences.theme" || op == "preferences.columns"
}

func accessCommand(q Request, owner string, brand access.Branding) access.Command {
	op := q.Op
	if op == "access.logout" && q.machineID != "" && q.Session == "" {
		op = access.CollectorForgetMachine
	}
	return access.Command{Owner: owner, Op: op, Session: q.Session, Grant: q.Grant, Name: q.Name,
		Password: q.Password, CurrentPassword: q.CurrentPassword, Recovery: q.Recovery,
		ResetNonce: q.ResetNonce, Remember: q.Remember, Profile: q.Profile, Activation: q.Activation,
		Theme: q.Theme, Columns: &q.Columns, Operation: q.Operation, Replace: q.Replace,
		ExpectedProfile: q.ExpectedProfile, ExpectedActivation: q.ExpectedActivation, Brand: brand,
		MachineID: q.machineID, InvitationID: q.invitationID, Role: access.Role(q.Role), Invite: q.Invite,
		Machine: q.Machine, MachineKey: q.MachineKey, User: q.User}
}

func accessData(v access.View, instance string, heartbeat int64) *Data {
	return &Data{ContractRevision: ProductRevision, ProductVersion: ProductVersion, Setup: v.Setup,
		Authenticated: v.Authenticated, Name: v.Name, Theme: v.Theme, Columns: v.Columns, Profile: v.Profile,
		Activation: v.Activation, Session: v.Session, Grant: v.Grant, Recovery: v.Recovery, ResetNonce: v.ResetNonce,
		Instance: instance, Heartbeat: heartbeat, CollectorAccess: collectorAccessData(v)}
}
