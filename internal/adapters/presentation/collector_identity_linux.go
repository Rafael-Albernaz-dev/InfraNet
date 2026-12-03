package presentation

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/ssh"
)

func collectorVerificationCode(fingerprint string) string {
	sum := sha256.Sum256([]byte(fingerprint))
	raw := strings.ToUpper(hex.EncodeToString(sum[:6]))
	return raw[:4] + "-" + raw[4:8] + "-" + raw[8:]
}

func collectorServerIdentity(key ssh.PublicKey, registered bool) CollectorServerIdentity {
	fingerprint := ssh.FingerprintSHA256(key)
	result := CollectorServerIdentity{Code: "OK", Fingerprint: fingerprint,
		KeyType: key.Type(), Registered: registered, VerificationCode: collectorVerificationCode(fingerprint)}
	var file string
	switch key.Type() {
	case ssh.KeyAlgoED25519:
		file = "ssh_host_ed25519_key.pub"
	case ssh.KeyAlgoRSA:
		file = "ssh_host_rsa_key.pub"
	case ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521:
		file = "ssh_host_ecdsa_key.pub"
	default:
		return result
	}
	result.ConsoleCommand = "ssh-keygen -lf /etc/ssh/" + file
	return result
}
