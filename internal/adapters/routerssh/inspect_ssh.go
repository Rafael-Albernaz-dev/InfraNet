package routerssh

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"strings"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/modules/equipment"
)

type SSHSnapshot struct {
	KEX         string         `json:"kex,omitempty"`
	HostKey     string         `json:"host_key_algorithm,omitempty"`
	KeyType     string         `json:"host_key_type,omitempty"`
	KeyBits     int            `json:"host_key_bits,omitempty"`
	Fingerprint string         `json:"fingerprint,omitempty"`
	ReadCipher  string         `json:"read_cipher,omitempty"`
	WriteCipher string         `json:"write_cipher,omitempty"`
	ReadMAC     string         `json:"read_mac,omitempty"`
	WriteMAC    string         `json:"write_mac,omitempty"`
	LastCode    equipment.Code `json:"last_code,omitempty"`
	LastAt      string         `json:"last_at,omitempty"`
}

func (r *Registry) InspectSSH(id string) SSHSnapshot {
	r.mu.Lock()
	e := r.entries[id]
	r.mu.Unlock()
	if e == nil {
		return SSHSnapshot{}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.sshInfo
}

func sshSnapshot(conn ssh.Conn, key ssh.PublicKey, fingerprint string) SSHSnapshot {
	snap := SSHSnapshot{}
	if meta, ok := conn.(ssh.AlgorithmsConnMetadata); ok {
		a := meta.Algorithms()
		snap.KEX, snap.HostKey = a.KeyExchange, a.HostKey
		snap.ReadCipher, snap.WriteCipher = a.Read.Cipher, a.Write.Cipher
		snap.ReadMAC, snap.WriteMAC = a.Read.MAC, a.Write.MAC
	}
	if key != nil {
		snap.KeyType, snap.KeyBits = key.Type(), publicKeyBits(key)
	}
	if digest, ok := strings.CutPrefix(fingerprint, "SHA256:"); ok {
		n := len(digest) / 2
		snap.Fingerprint = "SHA256:" + digest[:n] + strings.Repeat("*", len(digest)-n)
	}
	return snap
}

func publicKeyBits(key ssh.PublicKey) int {
	if cert, ok := key.(*ssh.Certificate); ok {
		key = cert.Key
	}
	cryptoKey, ok := key.(ssh.CryptoPublicKey)
	if !ok {
		return 0
	}
	switch k := cryptoKey.CryptoPublicKey().(type) {
	case *rsa.PublicKey:
		return k.N.BitLen()
	case *ecdsa.PublicKey:
		return k.Params().BitSize
	case ed25519.PublicKey:
		return len(k) * 8
	default:
		return 0
	}
}
