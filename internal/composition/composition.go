// Package composition connects concrete adapters outside the capability core.
package composition

import (
	"github.com/google/uuid"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"log"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"time"
)

func RuntimePath() string {
	if path := os.Getenv("INFRADESKTOP_RUNTIME"); path != "" {
		return path
	}
	u, e := user.Current()
	if e != nil || !regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`).MatchString(u.Username) {
		return "/invalid-infradesktop-runtime"
	}
	return filepath.Join("/run", "infradesktop-"+u.Username)
}

func StatePath() string {
	if p := os.Getenv("INFRADESKTOP_STATE"); p != "" {
		return p
	}
	u, e := user.Current()
	if e != nil || !regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`).MatchString(u.Username) {
		return "/invalid-infradesktop-state"
	}
	return filepath.Join("/var/lib", "infradesktop-"+u.Username)
}

func ClientStatePath() string {
	if p := os.Getenv("INFRADESKTOP_CLIENT_STATE"); p != "" {
		return p
	}
	home, e := os.UserHomeDir()
	if e != nil {
		return "/invalid-client-state"
	}
	return filepath.Join(home, ".local/state/infradesktop")
}

// devVaultEnabled is true only in the separate, uninstalled test daemon.
var devVaultEnabled = "false"

type equipmentIDs struct{}

func (equipmentIDs) ID() (string, equipment.Code) {
	id, e := uuid.NewRandom()
	if e != nil {
		return "", equipment.Unavailable
	}
	return id.String(), equipment.OK
}

func Daemon(dir string) (*ipc.Server, error) {
	return DaemonWithMode(dir, ModeLocal)
}

type Mode string

const (
	ModeLocal     Mode = "local"
	ModeCollector Mode = "coletor"
)

func DaemonWithMode(dir string, mode Mode) (*ipc.Server, error) {
	start := time.Now()
	instance, e := ipc.RandomID()
	if e != nil {
		return nil, e
	}
	activation, e := ipc.RandomID()
	if e != nil {
		return nil, e
	}
	uid := uint32(os.Getuid())
	open := storage.Open
	if mode == ModeCollector {
		open = storage.OpenCollector
	}
	store, e := open(StatePath())
	if e != nil {
		return nil, e
	}
	stored := time.Now()
	service := access.New(store, security.Crypto{}, time.Now, uid, activation, store)
	status := foundation.Status{Instance: instance, Activation: activation}
	server, e := ipc.ListenAccess(dir, uid, service, status, store.Close)
	if e != nil {
		store.Close()
		return server, e
	}
	server.AttachCollectorTransfer(StatePath(), store, vault.New(vault.Systemd))
	listening := time.Now()
	if e = mountCapabilities(server, service, store, mode); e != nil {
		server.Close()
		return nil, e
	}
	if mode == ModeCollector {
		mounted := time.Now()
		if e = server.EnableCollectorRelay(StatePath()); e != nil {
			server.Close()
			return nil, e
		}
		log.Printf("collector startup storage=%s ipc=%s capabilities=%s relay_and_keys=%s total=%s",
			stored.Sub(start), listening.Sub(stored), mounted.Sub(listening), time.Since(mounted), time.Since(start))
	}
	return server, nil
}
