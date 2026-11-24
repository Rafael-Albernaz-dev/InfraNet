package equipment

import (
	"context"
	"net/netip"
	"time"
)

const (
	APClientLinkScope = "ap-client"
	LinkOriginMAC     = "mac"
	EnlaceMACMaxAge   = 10 * time.Minute
)

type LinkBlock struct {
	Concentrator string `json:"concentrator_id"`
	Login        string `json:"login"`
	CPE          string `json:"cpe_id"`
}

type CPELinkStore interface {
	CPELinkBlocks(context.Context, string) ([]LinkBlock, Code)
	UnlinkCPE(context.Context, string, CPEUnlink) Code
	CorrectCPELink(context.Context, string, CPELinkCorrection) Code
}

type CPEUnlink struct {
	Scope      string    `json:"scope,omitempty"`
	Deactivate bool      `json:"deactivate,omitempty"`
	Pair       LinkBlock `json:"pair"`
	Revision   uint64    `json:"revision"`
	Operation  string    `json:"operation_id"`
}

type CPEBindInput struct {
	AP         string `json:"ap_id"`
	MAC        string `json:"mac,omitempty"`
	Interface  string `json:"interface,omitempty"`
	Address    string `json:"address"`
	Credential string `json:"credential_id"`
	RefusedJob string `json:"refused_job_id,omitempty"`
}

type CPEBindEffect struct {
	Link               RadioLink
	Source             PPInput
	Device             Device
	CredentialRevision uint64
	Reading            *RadioReading
	Registration       string
	APProof            *RadioReading
	Operation          string
}

type CPEManualBindStore interface {
	SaveVerifiedCPEBind(context.Context, string, CPEBindEffect) Code
}

type CPELinkCorrection struct {
	ManualOperation string
	Previous        RadioLink
	Next            RadioLink
	Source          PPInput
	Revision        uint64
	ReadingID       string
}

func LinkBlocked(blocks []LinkBlock, concentrator, login, cpe string) bool {
	for _, block := range blocks {
		if block.Concentrator == concentrator && block.Login == login && block.CPE == cpe {
			return true
		}
	}
	return false
}

func RadioLinkPresent(link RadioLink, reading *RadioReading) bool {
	if reading == nil || !reading.Compatible || reading.DeviceID != link.AP {
		return false
	}
	for _, c := range reading.Clients {
		if c.MAC == link.MAC && c.Interface == link.Interface && c.BSSID == link.BSSID {
			return true
		}
	}
	return false
}

func LoginByCaller(wlan string, sessions []EnlaceSession) (EnlaceSession, bool) {
	mac, valid := RadioMAC(wlan)
	if !valid {
		return EnlaceSession{}, false
	}
	var match EnlaceSession
	found := false
	for _, session := range sessions {
		caller, valid := RadioMAC(session.Row.Caller)
		if !valid || caller != mac || session.Row.State != "ONLINE" {
			continue
		}
		if found || session.Row.Duplicates > 1 || session.Row.Login == "" || session.Concentrator == "" {
			return EnlaceSession{}, false
		}
		match, found = session, true
	}
	return match, found
}

func ProvenCPELogin(address, wlan string, sessions []EnlaceSession) (EnlaceSession, bool) {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return EnlaceSession{}, false
	}
	match, found := LoginByCaller(wlan, sessions)
	if !found {
		return EnlaceSession{}, false
	}
	matches := 0
	for _, session := range sessions {
		rowIP, err := netip.ParseAddr(session.Row.Address)
		if err == nil && rowIP == ip && session.Row.State == "ONLINE" {
			matches++
		}
	}
	matchIP, err := netip.ParseAddr(match.Row.Address)
	if err != nil || matchIP != ip || matches != 1 {
		return EnlaceSession{}, false
	}
	return match, true
}
