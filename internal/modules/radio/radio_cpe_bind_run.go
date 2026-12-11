package radio

import (
	"context"
	"strings"

	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
)

func cpeBindRegistration(reading *RadioReading, input equipment.CPEBindInput, row PPRow) (RadioLink, Code) {
	if !equipment.IsAPRegistration(reading) {
		return RadioLink{}, RadioCodeLinkUnconfirmed
	}
	var match *RadioClient
	for i := range reading.Clients {
		client := &reading.Clients[i]
		if !equipment.AutoTrustConfirmed(client.MAC, row.Caller) || !matchesBindClient(*client, input) {
			continue
		}
		if match != nil {
			return RadioLink{}, RadioCodeLinkUnconfirmed
		}
		match = client
	}
	if match == nil {
		return RadioLink{}, RadioCodeLinkUnconfirmed
	}
	link, code := validatedRadioLink(&RadioLinkChoice{AP: input.AP, CPE: input.AP,
		MAC: match.MAC, Interface: match.Interface, BSSID: match.BSSID,
		Evidence: "Registration e caller-id", Origin: "manual"}, nil)
	if code != OK {
		return RadioLink{}, code
	}
	link.Scope = PPScope
	return *link, OK
}

func matchesBindClient(client RadioClient, input equipment.CPEBindInput) bool {
	return (input.MAC == "" || equipment.AutoTrustConfirmed(client.MAC, input.MAC)) &&
		(input.Interface == "" || client.Interface == input.Interface)
}

func (s *Service) runCPEBind(ctx context.Context, job *runningJob, plan cpeBindPlan) {
	defer s.WG.Done()
	defer job.Cancel()
	code := Cancelled
	defer func() { s.finishOnceRadioJob(ctx, job, code, nil) }()
	q := job.Command
	guard := func() Code {
		return s.authorized(ctx, q, func(uint64) Code {
			if plan.Source.Session == nil {
				return OK
			}
			// ignored: the current row is evidence checked by the resolver.
			_, c := s.currentBindSession(ctx, q.Scope.Profile, plan.Source.DeviceID, job.RadioInput.Revision, *plan.Source.Session)
			return c
		})
	}
	if code = guard(); code != OK {
		return
	}
	if code = s.proveCPEBindRegistration(ctx, q, job, &plan, guard); code != OK {
		return
	}
	if job.RadioInput.Bind.RefusedJob == "" {
		s.setCPEBindStage(job, equipment.CPEBindRead)
		code = s.readCPEBind(ctx, job, &plan, guard)
	} else {
		plan.Device.LastAttempt = &Attempt{Code: equipment.RadioCodeRemoteAuthFailed, State: "FAILED",
			At: PPTime(s.Now()), AuthPolicy: inventory.SSHAuthPolicy,
			DeviceRevision: plan.Device.Revision, CredentialRevision: plan.CredentialRevision}
	}
	if code != OK && job.RadioInput.Bind.RefusedJob == "" {
		if code == RadioCodeUnsupported && plan.firmware != "" {
			s.publishOnceRadioView(job, RadioView{CPENote: plan.firmware})
		}
		return
	}
	if code = guard(); code != OK {
		return
	}
	s.setCPEBindStage(job, equipment.CPEBindSave)
	store := s.Store.(equipment.CPEManualBindStore)
	code = s.authorized(ctx, q, func(uint64) Code {
		return store.SaveVerifiedCPEBind(ctx, q.Scope.Profile, plan.CPEBindEffect)
	})
	if code == OK {
		s.publishOnceRadioView(job, RadioView{Link: &plan.Link})
	}
}

func (s *Service) setCPEBindStage(job *runningJob, stage equipment.CPEBindStage) {
	s.Mu.Lock()
	job.View.CPEBindStage = stage
	s.Mu.Unlock()
}

func (s *Service) readCPEBind(ctx context.Context, job *runningJob, plan *cpeBindPlan, guard func() Code) Code {
	return s.readVerifiedCPE(ctx, job.Command.Scope.Profile, job.View.ID, plan, guard,
		func() { s.setCPEBindStage(job, equipment.CPEBindWLAN) })
}

func (s *Service) readVerifiedCPE(ctx context.Context, profile, readingID string, plan *cpeBindPlan,
	guard func() Code, verifyWLAN func(),
) Code {
	remote, ok := s.Remote.(RadioRemote)
	if !ok {
		return Unavailable
	}
	state, code := s.ContactCredential(ctx, profile, plan.Device.CredentialID)
	if code != OK {
		return code
	}
	d := &plan.Device
	cr := credential(&state, d.CredentialID)
	if cr == nil || cr.Metadata.Revision != plan.CredentialRevision {
		return Revision
	}
	if !s.VaultReady(&state) {
		return VaultUnavailable
	}
	if d.Fingerprint == "" {
		d.Fingerprint, code = s.inspectRadioTOFU(ctx, *d, guard)
		if code != OK {
			return code
		}
		d.TrustOrigin = "automatic-tofu"
	}
	secret, code := s.Vault.Open(state.Installation, state.Company, cr.Metadata.ID, cr.Metadata.Revision, cr.Envelope, state.WrappedKey)
	if code != OK {
		return code
	}
	r, code := remote.ReadRadio(ctx, *d, cr.Metadata.User, secret, equipment.RadioStandalone, guard)
	secret = ""
	return acceptCPERead(plan, r, code, readingID, verifyWLAN)
}

func acceptCPERead(plan *cpeBindPlan, r *RadioReading, code Code, readingID string, verifyWLAN func()) Code {
	if code == RadioCodeUnsupported || (code == OK && missingCPEWirelessIdentity(r)) {
		plan.firmware = identifiedCPEFirmware(r)
		return RadioCodeUnsupported
	}
	if code != OK {
		return code
	}
	if verifyWLAN != nil {
		verifyWLAN()
	}
	if !equipment.AutoTrustConfirmed(plan.Link.MAC, r.WirelessMAC) {
		return equipment.RadioCodeCPELinkMismatch
	}
	r.ID = readingID
	plan.Reading = r
	plan.Device.LastAttempt = nil
	plan.Link.Evidence = "MAC WLAN e Registration conferem"
	if plan.Link.Scope == PPScope {
		plan.Link.Evidence = "MAC WLAN, caller-id e Registration conferem"
	}
	return OK
}

func missingCPEWirelessIdentity(r *RadioReading) bool {
	if r == nil {
		return true
	}
	// ignored: the normalized address is only needed after the identity is verified.
	_, valid := RadioMAC(r.WirelessMAC)
	return !valid
}

func identifiedCPEFirmware(r *RadioReading) string {
	if r == nil || r.Family == equipment.RadioUnsupported {
		return ""
	}
	if r.Family == equipment.RadioIntelbrasWOM && r.Model == "" {
		return "Intelbras WOM"
	}
	return strings.TrimSpace(strings.Join([]string{r.Manufacturer, r.Model, r.Version}, " "))
}

func (s *Service) proveCPEBindRegistration(ctx context.Context, q Command, job *runningJob, plan *cpeBindPlan, guard func() Code) Code {
	input := *job.RadioInput.Bind
	reading, code := s.EnsureAPRegistration(ctx, q.Scope.Profile, input.AP, guard)
	if code != OK {
		return code
	}
	link, code := cpeBindRegistration(reading, input, plan.row)
	if code != OK {
		return code
	}
	plan.Link.MAC, plan.Link.Interface, plan.Link.BSSID = link.MAC, link.Interface, link.BSSID
	plan.Link.Evidence = link.Evidence
	plan.Registration, plan.APProof = reading.ID, reading
	if input.RefusedJob != "" {
		return s.validateKnownCPEIdentity(ctx, q.Scope.Profile, &plan.Link, plan.row)
	}
	return OK
}
