package equipment

import "net/netip"

const TrustModeAutomaticMAC = "automatic-mac-proof"

type AutoTrustEvidence struct {
	DeviceAddress  string
	StoredMAC      string
	SessionOnline  bool
	SessionAddress string
	SessionCaller  string
	APHasMAC       bool
}

// FollowCPELogin changes the address only when the session identifies the linked CPE.
func FollowCPELogin(current, storedMAC string, row PPRow) (string, bool) {
	if row.State != "ONLINE" || row.Duplicates > 1 || !AutoTrustConfirmed(storedMAC, row.Caller) {
		return current, false
	}
	address, valid := cpeSessionAddress(row.Address)
	old, oldValid := cpeSessionAddress(current)
	if !valid || (oldValid && old == address) {
		return current, false
	}
	return address.String(), true
}

// AutoTrustAllowed requires the current session and a matching WLAN association or caller ID.
func AutoTrustAllowed(e AutoTrustEvidence) bool {
	if !e.SessionOnline {
		return false
	}
	// ignored: the AP proof independently validates a stored WLAN MAC.
	if _, valid := RadioMAC(e.StoredMAC); !valid {
		return false
	}
	deviceIP, deviceValid := cpeSessionAddress(e.DeviceAddress)
	sessionIP, sessionValid := cpeSessionAddress(e.SessionAddress)
	if !deviceValid || !sessionValid || deviceIP != sessionIP {
		return false
	}
	return e.APHasMAC || AutoTrustConfirmed(e.StoredMAC, e.SessionCaller)
}

func AutoTrustConfirmed(storedMAC, observedMAC string) bool {
	stored, storedValid := RadioMAC(storedMAC)
	observed, observedValid := RadioMAC(observedMAC)
	return storedValid && observedValid && stored == observed
}

func cpeSessionAddress(value string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(value)
	ip = ip.Unmap()
	return ip, err == nil && ip.Zone() == "" && !ip.IsUnspecified() && !ip.IsMulticast()
}
