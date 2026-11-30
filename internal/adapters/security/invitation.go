package security

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/access"
)

const (
	invitationIterations = 2
	invitationMemoryKiB  = 19456
	invitationLanes      = 1
)

func InvitationSigner(code string) (ssh.Signer, error) {
	private, err := InvitationPrivateKey(code)
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(private)
}

func InvitationPrivateKey(code string) (ed25519.PrivateKey, error) {
	token, err := hex.DecodeString(code)
	if err != nil || len(token) != 32 {
		return nil, errors.New("invalid invitation")
	}
	defer clear(token)
	// The server generates each random token. A domain-separated hash of
	// that token supplies the same per-invitation salt to both peers.
	salt := sha256.New()
	// ignored: hash writes never return an error.
	_, _ = salt.Write([]byte("InfraNet collector invitation SSH key v2"))
	// ignored: hash writes never return an error.
	_, _ = salt.Write(token)
	seed := argon2.IDKey(token, salt.Sum(nil)[:16], invitationIterations, invitationMemoryKiB,
		invitationLanes, ed25519.SeedSize)
	defer clear(seed)
	return ed25519.NewKeyFromSeed(seed), nil
}

func (Crypto) InvitationKey(code string) (string, access.Code) {
	signer, err := InvitationSigner(code)
	if err != nil {
		return "", access.Unavailable
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), access.OK
}
