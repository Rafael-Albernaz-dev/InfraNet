package aidiag

import (
	"context"

	"infradesktop/internal/adapters/routerssh"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/testsupport/sshfixture"
)

// FixtureLiveReader executes closed-list live read commands against an sshfixture.Server.
// It lives strictly in _test.go so sshfixture is never compiled into production binaries.
type FixtureLiveReader struct {
	MemoryReader
	reg       *routerssh.Registry
	fix       *sshfixture.Server
	companyID string
	device    equipment.Device
}

func NewFixtureLiveReader(reg *routerssh.Registry, fix *sshfixture.Server, companyID, deviceID string) *FixtureLiveReader {
	dev := equipment.Device{
		ID:          deviceID,
		Name:        "Fixture-Router",
		Address:     "127.0.0.1",
		Port:        fix.Port(),
		Transport:   equipment.TransportSSH,
		Role:        equipment.RoleConcentrator,
		Active:      true,
		Fingerprint: fix.Fingerprint(),
		TrustOrigin: "pinned",
	}
	return &FixtureLiveReader{
		MemoryReader: *NewMemoryReader(dev),
		reg:          reg,
		fix:          fix,
		companyID:    companyID,
		device:       dev,
	}
}

func (f *FixtureLiveReader) RunLiveCommand(
	ctx context.Context, _ string, _ string, spec domaidiag.LiveCommandSpec,
) (string, domaidiag.Code) {
	target := equipment.PPTarget{
		Company: f.companyID,
		Device:  f.device,
		Credential: equipment.SealedCredential{
			Metadata: equipment.Credential{User: "reader"},
		},
	}
	check := func() equipment.Code { return equipment.OK }
	res := f.reg.RunAgentRead(ctx, target, sshfixture.Password, spec.Command, check)
	if res.Code != equipment.OK && res.Code != equipment.Partial {
		return "", domaidiag.CodeUnavailable
	}
	return res.Text, domaidiag.CodeOK
}
