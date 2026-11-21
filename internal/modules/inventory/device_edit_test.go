package inventory

import (
	"infradesktop/internal/modules/equipment"
	"testing"
)

func TestEditCredentialPreservesAddressAndTrustUpdatedDuringEdit(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		opened := Device{ID: "device", Revision: 5, Active: true, Address: "192.0.2.1", Port: 22,
			Transport: "ssh", Role: RoleCPE, CredentialID: "credential-original"}
		base := &equipment.DeviceEditBase{Address: opened.Address, Port: opened.Port, Transport: opened.Transport,
			Role: opened.Role, CredentialID: opened.CredentialID}
		next := opened
		next.CredentialID = "credential-new"
		revision := opened.Revision
		// Enlace follows a reconnect at a new address. First contact then records its pin.
		opened.Address = "192.0.2.2"
		opened.Revision++
		opened.Fingerprint = "trusted-key"
		if overlap {
			next.Address = "192.0.2.3"
		}
		code := prepareDeviceUpdate(&opened, Command{Op: "inventory.update", Revision: revision, EditBase: base}, &next)
		if overlap {
			if code != Revision {
				t.Fatalf("overlapping edit: got %s, want %s", code, Revision)
			}
			continue
		}
		if code != OK || next.Address != opened.Address || next.Fingerprint != opened.Fingerprint ||
			next.CredentialID != "credential-new" || next.Revision != opened.Revision+1 {
			t.Fatalf("credential edit must preserve the new endpoint and key: code=%s device=%+v", code, next)
		}
	}
}
