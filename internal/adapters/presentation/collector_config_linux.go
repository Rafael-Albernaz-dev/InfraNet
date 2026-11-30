package presentation

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"infradesktop/internal/adapters/ipc"
)

func (c *collectorDesktop) remoteClient(host, key string) (*ipc.AccountClient, error) {
	endpoint, err := ipc.DesktopCollectorEndpoint(c.dir, host, key)
	if err != nil {
		return nil, err
	}
	return ipc.NewCollectorAccountClient(endpoint, ipc.DesktopCollectorGrantDir(c.dir), c.uid)
}

func saveCollectorConfiguration(dir string, config collectorConfiguration) error {
	data, err := json.Marshal(config)
	if err != nil {
		return err
	}
	return writeCollectorFile(dir, ipc.CollectorConfigName, data)
}

func collectorMachineKey(dir string) (string, string, error) {
	path := filepath.Join(dir, "collector_ed25519")
	contents, err := readCollectorPrivateKey(path)
	if err == nil {
		defer clear(contents)
		signer, err := ssh.ParsePrivateKey(contents)
		if err != nil || signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
			return "", "", errors.New("invalid collector machine key")
		}
		return path, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	defer clear(private)
	block, err := ssh.MarshalPrivateKey(private, "InfraNet")
	if err != nil {
		return "", "", err
	}
	defer clear(block.Bytes)
	data := pem.EncodeToMemory(block)
	defer clear(data)
	if err = writeCollectorFile(dir, filepath.Base(path), data); err != nil {
		return "", "", err
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		return "", "", err
	}
	return path, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), nil
}

func readCollectorPrivateKey(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 8192 {
		return nil, errors.New("unsafe collector machine key")
	}
	return os.ReadFile(path)
}

func writeCollectorFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".collector-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	// ignored: a short write is reported by os.File as an error.
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
