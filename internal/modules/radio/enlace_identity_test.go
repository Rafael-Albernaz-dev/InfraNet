package radio

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestCPEBindingWarningDistinguishesRouterAndBridge(t *testing.T) {
	const wlan = "02:00:5E:00:00:10"
	const other = "02:00:5E:00:00:20"
	row := PPRow{State: "ONLINE", Caller: other}
	summary := &equipment.RadioSummary{NetworkMode: equipment.CPENetworkRouter, WirelessMAC: wlan}
	if !mismatchingCPESession(summary, wlan, row) {
		t.Fatal("router session with other caller was not detected")
	}
	summary.NetworkMode = equipment.CPENetworkBridge
	if mismatchingCPESession(summary, wlan, row) {
		t.Fatal("the expected bridged caller was treated as another CPE")
	}
	summary.WirelessMAC = other
	if !mismatchingCPESession(summary, wlan, row) {
		t.Fatal("the CPE WLAN conflicted with the saved link even in bridge")
	}
}

func TestCPEProofExpiresAndRequiresTheCurrentCompleteObservation(t *testing.T) {
	now := time.Now()
	o := &equipment.PPObservation{ID: "current", Provenance: equipment.PPProvenance{Ended: equipment.PPTime(now)},
		Quality: equipment.PPQuality{Status: "complete", MembershipChecked: true, Terminated: true}}
	if !currentCPEObservation(o, "current", now) {
		t.Fatal("complete current observation rejected")
	}
	if currentCPEObservation(o, "old", now) || currentCPEObservation(o, "current", now.Add(cpeEvidenceAge+time.Second)) {
		t.Fatal("noncurrent or expired observation accepted")
	}
	o.Quality.MembershipChecked = false
	if currentCPEObservation(o, "current", now) {
		t.Fatal("unverified membership accepted")
	}
}
