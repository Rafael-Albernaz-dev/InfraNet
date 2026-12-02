package vault

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"infradesktop/internal/modules/equipment"
	"testing"
)

func TestSealAndOpenAtlasKeyRespectsPurposeAndCompany(t *testing.T) {
	master := make([]byte, 32)
	if _, err := rand.Read(master); err != nil {
		t.Fatal(err)
	}
	v := New(func() ([]byte, error) {
		return append([]byte(nil), master...), nil
	})
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sealed, wrapped, code := v.SealAtlasKey("inst_1", "comp_a", "key_1", priv, nil)
	if code != equipment.OK || len(sealed) == 0 || len(wrapped) == 0 {
		t.Fatalf("SealAtlasKey failed: code=%s", code)
	}
	opened, code := v.OpenAtlasKey("inst_1", "comp_a", "key_1", sealed, wrapped)
	if code != equipment.OK || !bytes.Equal(opened, priv) {
		t.Fatalf("OpenAtlasKey mismatch: code=%s", code)
	}
	if _, wrongCompany := v.OpenAtlasKey("inst_1", "comp_b", "key_1", sealed, wrapped); wrongCompany == equipment.OK {
		t.Fatal("expected OpenAtlasKey to fail for another company")
	}
	if _, wrongKey := v.OpenAtlasKey("inst_1", "comp_a", "key_2", sealed, wrapped); wrongKey == equipment.OK {
		t.Fatal("expected OpenAtlasKey to fail for another key_id")
	}
	if _, wrongPurpose := v.OpenConfig("inst_1", "comp_a", "key_1", sealed, wrapped); wrongPurpose == equipment.OK {
		t.Fatal("expected OpenConfig to fail on atlas-collector-key envelope")
	}
}
