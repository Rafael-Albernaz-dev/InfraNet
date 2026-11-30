package security

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
)

func TestInvitationKeyDerivation(t *testing.T) {
	code := strings.Repeat("49", 32)
	raw, err := hex.DecodeString(code)
	if err != nil {
		t.Fatal(err)
	}
	salt := sha256.Sum256(append([]byte("InfraNet collector invitation SSH key v2"), raw...))
	seed := argon2.IDKey(raw, salt[:16], 2, 19456, 1, ed25519.SeedSize)
	want := ed25519.NewKeyFromSeed(seed)
	one, err := InvitationPrivateKey(code)
	if err != nil || !one.Equal(want) {
		t.Fatal("invitation derivation disagrees with the fixed Argon2id profile")
	}
	again, err := InvitationPrivateKey(code)
	if err != nil || !again.Equal(one) {
		t.Fatal("same code did not reconstruct the key")
	}
	two, err := InvitationPrivateKey(strings.Repeat("50", 32))
	if err != nil || two.Equal(one) {
		t.Fatal("different code must produce a different key")
	}
	if _, err = InvitationPrivateKey("short"); err == nil {
		t.Fatal("invalid token length accepted")
	}
}
