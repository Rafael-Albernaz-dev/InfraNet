package vault

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"

	"infradesktop/internal/modules/equipment"
)

const pseudonymPurpose = "ai-pseudonym"
const maxPseudonymBytes = 4096

// PseudonymTag derives a deterministic keyed lookup token bound to company,
// entity kind, and normalized value using the local vault master key.
func (v *Vault) PseudonymTag(company, kind, value string) (string, equipment.Code) {
	key, err := v.master()
	if err != nil {
		return "", equipment.VaultUnavailable
	}
	defer clear(key)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("ai-pseudonym-v1\x00"))
	mac.Write([]byte(company))
	mac.Write([]byte{0})
	mac.Write([]byte(kind))
	mac.Write([]byte{0})
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil)), equipment.OK
}

// SealPseudonym encrypts a real identifier with the local vault master key and
// a company-bound data key so plaintext never touches the SQLite file.
func (v *Vault) SealPseudonym(
	installation, company, alias, value string, wrapped []byte,
) ([]byte, []byte, equipment.Code) {
	scope := binding{
		installation: installation,
		company:      company,
		id:           alias,
		purpose:      pseudonymPurpose,
		revision:     1,
		maximum:      maxPseudonymBytes,
	}
	return v.sealPurpose(scope, value, wrapped)
}

// OpenPseudonym decrypts a previously sealed pseudonym entry using the local vault.
func (v *Vault) OpenPseudonym(
	installation, company, alias string, sealed, wrapped []byte,
) (string, equipment.Code) {
	scope := binding{
		installation: installation,
		company:      company,
		id:           alias,
		purpose:      pseudonymPurpose,
		revision:     1,
		maximum:      maxPseudonymBytes,
	}
	return v.openPurpose(scope, sealed, wrapped)
}
