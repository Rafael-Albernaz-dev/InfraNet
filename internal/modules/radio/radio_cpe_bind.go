package radio

import (
	"context"
	"net/netip"
	"time"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

type cpeBindPlan struct {
	equipment.CPEBindEffect
	row      PPRow
	firmware string
}

func (s *Service) startCPEBind(ctx context.Context, q Command, in RadioInput) (*Job, Code) {
	if !access.ValidCompanyID(in.Operation) || !validBindSource(in) || !access.ValidCompanyID(in.Bind.AP) ||
		!access.ValidCompanyID(in.Bind.Credential) || in.Mode != RadioOnce {
		return nil, Invalid
	}
	// ignored: only the presence of the capability matters before launching.
	if _, ok := s.Store.(equipment.CPEManualBindStore); !ok {
		return nil, Unavailable
	}
	plan, code := s.prepareCPEBind(ctx, q, in)
	if code != OK {
		return nil, code
	}
	q.Operation = in.Operation
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.prune()
	if s.Closed {
		return nil, Unavailable
	}
	if job, code := s.existingRadioJobLocked(q, radioStartPlan{input: in, devices: []Device{plan.Device}}); job != nil || code != OK {
		return job, code
	}
	if code := s.checkCPEBindRefusal(q, in, plan.CredentialRevision); code != OK {
		return nil, code
	}
	if code := s.radioJobCapacityLocked(0); code != OK {
		return nil, code
	}
	return s.launchCPEBind(q, in, plan)
}

func validBindSource(in RadioInput) bool {
	if in.RowID == "" {
		// ignored: the stored AP observation provides the canonical MAC.
		_, mac := RadioMAC(in.Bind.MAC)
		return mac && in.ObservationID == "" && in.DeviceID == in.Bind.AP && in.Bind.RefusedJob == ""
	}
	return validRadioSourceIDs(in)
}

func (s *Service) checkCPEBindRefusal(q Command, in RadioInput, revision uint64) Code {
	if in.Bind.RefusedJob == "" {
		return OK
	}
	old := s.Jobs[in.Bind.RefusedJob]
	if old == nil || !sameScope(q, old.Command) || !old.Released || old.View.Code != equipment.RadioCodeRemoteAuthFailed ||
		old.CredentialRevision != revision || s.Now().Sub(old.Finished) > 5*time.Minute {
		return RadioCodeLinkUnconfirmed
	}
	request := *in.Bind
	request.RefusedJob = ""
	withoutFallback := in
	withoutFallback.Bind = &request
	if !sameRadioStartRequest(q, withoutFallback, old) {
		return RadioCodeLinkUnconfirmed
	}
	return OK
}

func (s *Service) launchCPEBind(q Command, in RadioInput, plan cpeBindPlan) (*Job, Code) {
	id, code := s.IDs.ID()
	if code != OK {
		return nil, code
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*QueryBudget)
	job := &runningJob{Command: q, Device: plan.Device, CredentialRevision: plan.CredentialRevision,
		RadioInput: in, Cancel: cancel, View: Job{ID: id, DeviceID: plan.Device.ID, Kind: q.Op, State: "RUNNING", Code: OK,
			CPEBindStage: equipment.CPEBindAP}}
	s.Jobs[id] = job
	s.WG.Add(1)
	go s.runCPEBind(ctx, job, plan)
	return copyJob(job), OK
}

func (s *Service) prepareCPEBind(ctx context.Context, q Command, in RadioInput) (cpeBindPlan, Code) {
	var plan cpeBindPlan
	row, code := s.cpeBindSource(ctx, q, in)
	if code != OK {
		return plan, code
	}
	address, err := netip.ParseAddr(in.Bind.Address)
	if err != nil || !address.IsGlobalUnicast() || address.IsLoopback() {
		return plan, Invalid
	}
	if in.Bind.RefusedJob != "" && row.Address != address.String() {
		return plan, ObservationIncompatible
	}
	state, code := s.Store.ReadEquipment(ctx, q.Scope.Profile)
	if code != OK {
		return plan, code
	}
	if !validEnlaceAP(device(&state, in.Bind.AP)) {
		return plan, ObservationIncompatible
	}
	target, code := cpeBindDevice(state.Devices, in, address.String(), row.Login)
	if code != OK {
		return plan, code
	}
	if code = s.checkBindOccupant(ctx, q.Scope.Profile, target, row); code != OK {
		return plan, code
	}
	cr := credential(&state, target.CredentialID)
	if cr == nil {
		return plan, MissingCredential
	}
	link := RadioLink{AP: in.Bind.AP, MAC: row.Caller, CPE: target.ID, Concentrator: in.DeviceID,
		Login: row.Login, Scope: PPScope, Origin: "manual", At: PPTime(s.Now()), PPPInterface: enlaceInterface(row)}
	if in.RowID == "" {
		link.Scope = equipment.APClientLinkScope
	}
	source := radioLinkSource(in)
	if row.Login != "" {
		id := equipment.IdentityOfSession(row)
		source.Session = &id
	}
	return cpeBindPlan{CPEBindEffect: equipment.CPEBindEffect{
		Link: link, Source: source, Device: target, CredentialRevision: cr.Metadata.Revision, Operation: in.Operation,
	}, row: row}, OK
}

func (s *Service) cpeBindSource(ctx context.Context, q Command, in RadioInput) (PPRow, Code) {
	if in.RowID == "" {
		return PPRow{Caller: in.Bind.MAC}, OK
	}
	if in.Session != nil {
		current, code := s.currentBindSession(ctx, q.Scope.Profile, in.DeviceID, in.Revision, *in.Session)
		return current.Row, code
	}
	row, code := s.radioRow(ctx, q, in)
	if code != OK {
		return PPRow{}, code
	}
	if row == nil || row.State != "ONLINE" || row.Duplicates > 1 {
		return PPRow{}, ObservationIncompatible
	}
	return *row, OK
}

func cpeBindDevice(devices []Device, in RadioInput, address, login string) (Device, Code) {
	var original *Device
	for _, current := range devices {
		if current.Role != RoleCPE || current.Address != address {
			continue
		}
		if original != nil || !CollectionActive(current) || (current.CPELogin != nil && login == "") {
			return Device{}, RadioCodeLinkUnconfirmed
		}
		copy := current
		original = &copy
	}
	d := Device{ID: in.Operation, Name: "CPE " + address, Address: address,
		Role: RoleCPE, Transport: TransportSSH, Port: 22, Active: true, Revision: 1}
	if original != nil {
		d = *original
	}
	d.CredentialID = in.Bind.Credential
	return d, ValidateDevice(d)
}

func (s *Service) currentBindSession(ctx context.Context, profile, concentrator string, revision uint64,
	identity equipment.SessionIdentity,
) (equipment.EnlaceSession, Code) {
	enlace, ok := s.Store.(equipment.EnlaceStore)
	if !ok {
		return equipment.EnlaceSession{}, Unavailable
	}
	current, code := equipment.CurrentSessionIdentity(ctx, enlace, profile, concentrator, identity)
	if code != OK {
		return current, code
	}
	store, ok := s.Store.(PPStore)
	if !ok {
		return current, Unavailable
	}
	view, code := store.PPCurrent(ctx, profile, concentrator)
	if code != OK {
		return current, code
	}
	target, code := store.ReadPPTarget(ctx, profile, concentrator, false)
	if code != OK {
		return current, code
	}
	if revision != 0 && target.Device.Revision != revision {
		return current, Revision
	}
	if target.Device.Role != RoleConcentrator || view.Current == nil ||
		!radioProvenanceMatchesTarget(view.Current.Provenance, target) {
		return current, equipment.CodePingSessionChanged
	}
	return current, OK
}

func (s *Service) checkBindOccupant(ctx context.Context, profile string, d Device, row PPRow) Code {
	if d.CPELogin == nil || d.CPELogin.Login == row.Login {
		return OK
	}
	store, ok := s.Store.(equipment.EnlaceStore)
	if !ok {
		return Unavailable
	}
	sessions, code := store.EnlaceSessions(ctx, profile)
	if code != OK {
		return code
	}
	current, found := equipment.ProvenCPELogin(d.Address, row.Caller, sessions)
	if !found || current.Row.Login != row.Login {
		return RadioCodeLinkUnconfirmed
	}
	return OK
}
