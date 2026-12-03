package vault

import (
	"encoding/hex"
	"errors"

	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/cfgbackup"
	"infradesktop/internal/modules/equipment"
)

// ExportCompanyKey is used only by the authenticated computer-to-collector
// migration. The caller owns and clears the key after transport.
func (v *Vault) ExportCompanyKey(installation, company string, wrapped []byte) ([]byte, string, error) {
	master, err := v.master()
	if err != nil {
		return nil, "", err
	}
	defer clear(master)
	return v.dataKey(installation, company, wrapped, master)
}

// ImportCompanyKey rewraps the same data key for the collector so that
// credential and configuration records keep their authenticated bindings.
func (v *Vault) ImportCompanyKey(installation, company, keyID string, key []byte) ([]byte, error) {
	id, decodeErr := hex.DecodeString(keyID)
	if len(key) != 32 || !access.ValidCompanyID(company) || decodeErr != nil || len(id) != 16 {
		return nil, errors.New("invalid transferred company key")
	}
	master, err := v.master()
	if err != nil {
		return nil, err
	}
	defer clear(master)
	return v.seal(master, key, aad("company-key", installation, company, keyID, 1), keyID)
}

func (v *Vault) VerifyCredential(installation, company, id string, revision uint64, body, wrapped []byte) bool {
	plain, code := v.openPurposeBytes(binding{installation, company, id, "read-credential", revision, 1024}, body, wrapped)
	clear(plain)
	return code == equipment.OK
}

func (v *Vault) VerifyConfig(installation, company, id string, body, wrapped []byte) bool {
	plain, code := v.openPurposeBytes(binding{installation, company, id, "config-backup", 1, cfgbackup.MaxBytes}, body, wrapped)
	clear(plain)
	return code == equipment.OK
}
