package inventory

import (
	"context"
	"fmt"
	"infradesktop/internal/modules/equipment"
	"net/netip"
	"strings"
	"time"
)

func canonicalizeMutation(q *Command) Code {
	switch q.Op {
	case equipment.SetPulsePolicyOp, equipment.RemovePulsePolicyOp:
		return validatePulsePolicyCommand(*q)
	case "inventory.register", "inventory.enroll", "inventory.create", "inventory.update":
		if code := canonicalizeDeviceMutation(q); code != OK {
			return code
		}
	}
	if q.Op == "inventory.register" || q.Op == "inventory.enroll" || q.Op == "credential.put" {
		q.User = strings.TrimSpace(q.User)
		q.Alias = strings.TrimSpace(q.Alias)
	}
	if !ValidID(q.Operation) || !ValidID(q.ID) {
		return Invalid
	}
	return OK
}

func canonicalizeDeviceMutation(q *Command) Code {
	q.Name = strings.TrimSpace(q.Address)
	q.Block = ""
	if q.Role == "" {
		q.Role = RoleOther
	}
	if !equipment.ValidInventoryRole(q.Role) {
		return Invalid
	}
	q.Address = strings.TrimSpace(q.Address)
	if ip, err := netip.ParseAddr(q.Address); err == nil {
		q.Address = ip.String()
	}
	return OK
}

func buildMutationStamp(q Command, secretStamp string) string {
	parts := []string{
		q.Op, q.ID, q.Name, q.Address, fmt.Sprint(q.Port), string(q.Transport),
		q.CredentialID, fmt.Sprint(q.Revision), fmt.Sprint(q.Active),
		q.Alias, q.User, secretStamp, fmt.Sprint(q.Affected),
	}
	stamp := fmt.Sprintf("%q", parts) + fmt.Sprintf(";group:%q;contact-secret:%q", q.GroupID, q.ContactSecretStamp)
	if q.EditBase != nil {
		stamp += fmt.Sprintf(";edit-base:%q", fmt.Sprint(*q.EditBase))
	}
	if q.Block != "" {
		stamp += fmt.Sprintf(";block:%q", q.Block)
	}
	if q.Role != "" && q.Role != RoleOther {
		stamp += ";role:" + string(q.Role)
	}
	if q.Note != "" || q.Op == "inventory.set-note" {
		stamp += fmt.Sprintf(";note:%q", q.Note)
	}
	if q.MaintenanceUntil != "" || q.MaintenanceReason != "" {
		stamp += fmt.Sprintf(";maint:%q:%q", q.MaintenanceUntil, q.MaintenanceReason)
	}
	if pulsePolicyWrite(q.Op) {
		stamp += fmt.Sprintf(";pulse:%d:%d:%d", q.PulsePolicy.PingSeconds, q.PulsePolicy.LossesToOffline, q.PulsePolicy.ReadSeconds)
	}
	return stamp
}

func (s *Service) mutate(ctx context.Context, q Command, v *View) Code {
	if c := canonicalizeMutation(&q); c != OK {
		return c
	}
	secretStamp := ""
	if q.Op == "credential.put" || q.Op == "inventory.enroll" {
		var c Code
		secretStamp, c = s.Vault.Stamp(q.Secret)
		if c != OK {
			return c
		}
	}
	stamp := buildMutationStamp(q, secretStamp)
	mutated := false
	c := s.Store.UpdateEquipment(ctx, q.Scope.Profile, func(st *State) Code {
		return s.applyMutationState(ctx, st, q, &stamp, v, &mutated)
	})
	if c == OK && mutated {
		if pulsePolicyWrite(q.Op) {
			s.NotifyInvalidation()
		} else if !mutationKeptRevision(q, v) {
			s.Invalidate(q.Scope.Profile, q.ID, q.Op == "credential.put" || q.Op == "credential.delete")
		}
	}
	return c
}

func (s *Service) applyMutationState(ctx context.Context, st *State, q Command, stamp *string, v *View, mutated *bool) Code {
	if replayed, c := checkMutationReplay(st, q, *stamp, v); replayed {
		return c
	}
	if len(st.Operations) >= MaxOperations {
		return Limit
	}
	if q.PendingCredential != nil {
		if code := commitInlineCredential(st, q); code != OK {
			return code
		}
	}
	if c := s.dispatchMutationOp(ctx, st, q, stamp, v); c != OK {
		return c
	}
	st.Operations = append(st.Operations, Operation{ID: q.Operation, Stamp: *stamp, Entity: q.ID})
	*mutated = true
	return OK
}

func checkMutationReplay(st *State, q Command, stamp string, v *View) (bool, Code) {
	for _, op := range st.Operations {
		if op.ID != q.Operation {
			continue
		}
		if !matchingMutationStamp(op.Stamp, stamp, q.Op) {
			return true, Revision
		}
		if pulsePolicyWrite(q.Op) {
			return true, readPulsePolicy(st, q, v)
		}
		if q.Op == "credential.put" {
			r := CredentialByID(st, op.Entity)
			if r == nil {
				return true, Unavailable
			}
			m := r.Metadata
			m.Links = CredentialLinks(st, m.ID)
			v.Credential = &m
		} else {
			v.Device = DeviceByID(st, op.Entity)
		}
		return true, OK
	}
	return false, OK
}

func matchingMutationStamp(recorded, expected, op string) bool {
	if recorded == expected {
		return true
	}
	return op == "trust.reset" && strings.HasPrefix(recorded, expected+";previous:")
}

func (s *Service) dispatchMutationOp(ctx context.Context, st *State, q Command, stamp *string, v *View) Code {
	switch q.Op {
	case "credential.default-set":
		return mutateCredentialDefault(st, q, v)
	case "credential.put":
		return s.mutateCredentialPut(st, q, v)
	case "credential.delete":
		return deleteCredential(st, q)
	case "inventory.enroll":
		return s.mutateEnroll(st, q, v)
	case "trust.reset":
		return mutateTrustReset(st, q, stamp, v)
	case equipment.SetPulsePolicyOp, equipment.RemovePulsePolicyOp:
		return s.setPulsePolicy(st, q, v)
	case "inventory.create", "inventory.update", "inventory.set-active":
		return mutateDeviceSave(st, q, v)
	case "inventory.set-note", "inventory.maintenance-start", "inventory.maintenance-end", "inventory.trash", "inventory.restore":
		return s.mutateWorkspaceOp(ctx, st, q, v)
	default:
		return Invalid
	}
}

func mutateCredentialDefault(st *State, q Command, v *View) Code {
	if !validRadioDefaultRole(q.Role) {
		return Invalid
	}
	if CredentialByID(st, q.CredentialID) == nil {
		return MissingCredential
	}
	if st.CredentialDefaults == nil {
		st.CredentialDefaults = map[string]string{}
	}
	st.CredentialDefaults[string(q.Role)] = q.CredentialID
	v.CredentialDefaults = st.CredentialDefaults
	return OK
}

func (s *Service) mutateEnroll(st *State, q Command, v *View) Code {
	if !s.VaultReady(st) {
		return VaultUnavailable
	}
	if !canEnrollNewDevice(st, q) {
		return Revision
	}
	if len(st.Devices) >= MaxDevices || len(st.Credentials) >= MaxCredentials {
		return Limit
	}
	d := Device{
		Role: q.Role, ID: q.ID, Name: q.Name, Block: q.Block, GroupID: q.GroupID, Address: q.Address, Port: q.Port,
		Transport: q.Transport, CredentialID: q.ID, Revision: 1, Active: true,
	}
	if !groupExists(st.Groups, d.GroupID) {
		return Invalid
	}
	if c := ValidateDevice(d); c != OK {
		return c
	}
	if c := ValidateCredential(q.Name, q.User, q.Secret); c != OK {
		return c
	}
	envelope, wrapped, c := s.Vault.Seal(st.Installation, st.Company, q.ID, 1, q.Secret, st.WrappedKey)
	if c != OK {
		return c
	}
	st.WrappedKey = wrapped
	meta := Credential{ID: q.ID, Alias: q.Name, User: q.User, Revision: 1}
	st.Credentials = append(st.Credentials, SealedCredential{Metadata: meta, Envelope: envelope})
	st.Devices = append(st.Devices, d)
	v.Device = &d
	return OK
}

func canEnrollNewDevice(st *State, q Command) bool {
	return q.Revision == 0 &&
		q.CredentialID == "" &&
		DeviceByID(st, q.ID) == nil &&
		CredentialByID(st, q.ID) == nil
}

func mutateTrustReset(st *State, q Command, stamp *string, v *View) Code {
	d := DeviceByID(st, q.ID)
	if d == nil || d.Revision != q.Revision {
		return Revision
	}
	if !CollectionActive(*d) {
		return Inactive
	}
	if d.Fingerprint == "" {
		return TrustRequired
	}
	*stamp += fmt.Sprintf(";previous:%q:%q", d.Fingerprint, fmt.Sprint(d.TrustAcceptance))
	d.Fingerprint = ""
	d.TrustAcceptance = nil
	d.Revision++
	d.LastAttempt = nil
	v.Device = d
	return OK
}

func mutateDeviceSave(st *State, q Command, v *View) Code {
	old := DeviceByID(st, q.ID)
	d := Device{
		Role: q.Role, ID: q.ID, Name: q.Name, Block: q.Block, GroupID: q.GroupID, Address: q.Address, Port: q.Port,
		Transport: q.Transport, CredentialID: q.CredentialID, Revision: 1, Active: true,
	}
	if q.Op == "inventory.create" {
		if c := prepareDeviceCreate(st, old, q, &d); c != OK {
			return c
		}
	} else {
		if c := prepareDeviceUpdate(old, q, &d); c != OK {
			return c
		}
	}
	if !groupExists(st.Groups, d.GroupID) {
		return Invalid
	}
	if c := ValidateDevice(d); c != OK {
		return c
	}
	if d.CredentialID != "" && CredentialByID(st, d.CredentialID) == nil {
		return MissingCredential
	}
	if code := applyContactOutcome(st, q, &d); code != OK {
		return code
	}
	if old != nil {
		*old = d
	} else {
		st.Devices = append(st.Devices, d)
	}
	v.Device = &d
	return OK
}

func prepareDeviceCreate(st *State, old *Device, q Command, d *Device) Code {
	if d.CredentialID == "" {
		d.CredentialID = st.CredentialDefaults[string(d.Role)]
	}
	if old != nil || q.Revision != 0 {
		return Revision
	}
	if len(st.Devices) >= MaxDevices {
		return Limit
	}
	return OK
}

func prepareDeviceUpdate(old *Device, q Command, d *Device) Code {
	if old == nil || q.Revision == 0 || old.Revision < q.Revision {
		return Revision
	}
	if q.EditBase != nil && q.Op == "inventory.update" {
		if !mergeDeviceEdit(d, *old, *q.EditBase) {
			return Revision
		}
	} else if old.Revision != q.Revision {
		return Revision
	}
	d.Name = old.Name
	d.Revision = deviceUpdateRevision(*d, *old, q.Op)
	d.Active = old.Active
	d.Note = old.Note
	d.Maintenance = old.Maintenance
	d.TrashedAt = old.TrashedAt
	if q.Op == "inventory.set-active" {
		*d = *old
		d.Active = q.Active
		d.Revision++
	}
	if sameDeviceEndpoint(*d, *old) {
		d.Identity = old.Identity
		d.Fingerprint = old.Fingerprint
		d.TrustOrigin = old.TrustOrigin
		d.TrustAcceptance = old.TrustAcceptance
		if d.CredentialID == old.CredentialID {
			d.Result = old.Result
			d.LastAttempt = old.LastAttempt
		}
	}
	return OK
}

func sameDeviceEndpoint(a, b Device) bool {
	return a.Address == b.Address && a.Port == b.Port && a.Transport == b.Transport
}

func applyContactOutcome(st *State, q Command, d *Device) Code {
	if q.Contact != nil {
		acceptContact(d, q.Contact, q.Scope.Profile, q.UID, time.Now())
	}
	if q.ContactCode != "" && q.ContactCode != OK {
		d.LastAttempt = &Attempt{Code: q.ContactCode, State: "FAILED", At: PPTime(time.Now()),
			DeviceRevision: d.Revision, AuthPolicy: SSHAuthPolicy}
		if cr := CredentialByID(st, d.CredentialID); cr != nil {
			d.LastAttempt.CredentialRevision = cr.Metadata.Revision
		}
	}
	if q.ContactCredentialRevision != 0 {
		cr := CredentialByID(st, d.CredentialID)
		if cr == nil || cr.Metadata.Revision != q.ContactCredentialRevision {
			return Revision
		}
	}
	return OK
}
