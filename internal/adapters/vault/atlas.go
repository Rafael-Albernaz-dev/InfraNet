package vault

import (
	"crypto/ed25519"
	"encoding/base64"
	"infradesktop/internal/modules/equipment"
)

const (
	atlasKeyPurpose  = "atlas-collector-key"
	atlasKeyMaxBytes = 256
)

func (v *Vault) SealAtlasKey(
	installation, company, keyID string, privateKey, wrapped []byte,
) ([]byte, []byte, equipment.Code) {
	if len(privateKey) != ed25519.PrivateKeySize || keyID == "" {
		return nil, nil, equipment.VaultUnavailable
	}
	encoded := base64.StdEncoding.EncodeToString(privateKey)
	return v.sealPurpose(binding{installation, company, keyID, atlasKeyPurpose, 1, atlasKeyMaxBytes}, encoded, wrapped)
}

func (v *Vault) OpenAtlasKey(
	installation, company, keyID string, body, wrapped []byte,
) ([]byte, equipment.Code) {
	if len(body) == 0 || len(wrapped) == 0 || keyID == "" {
		return nil, equipment.VaultUnavailable
	}
	encoded, code := v.openPurpose(binding{installation, company, keyID, atlasKeyPurpose, 1, atlasKeyMaxBytes}, body, wrapped)
	if code != equipment.OK {
		return nil, code
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		clear(raw)
		return nil, equipment.VaultUnavailable
	}
	return raw, equipment.OK
}
