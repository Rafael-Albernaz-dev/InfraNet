package ipc

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"infradesktop/internal/modules/access"
)

const bootstrapFile = "collector-bootstrap"

type collectorBootstrap struct {
	id, key string
}

func readCollectorBootstrap(state string, uid uint32) (collectorBootstrap, error) {
	path := filepath.Join(state, bootstrapFile)
	// ignored: only mode and ownership determine whether to accept this file.
	if _, err := privateFile(path, uid, 0); err != nil {
		// ignored: absence is the only permissive result for a missing bootstrap key.
		if _, statErr := os.Lstat(path); errors.Is(statErr, os.ErrNotExist) {
			return collectorBootstrap{}, nil
		}
		return collectorBootstrap{}, err
	}
	body, err := os.ReadFile(path)
	if err != nil {
		return collectorBootstrap{}, err
	}
	id, key, ok := strings.Cut(strings.TrimSuffix(string(body), "\n"), "\n")
	if !ok {
		return collectorBootstrap{}, errUnsafe
	}
	if !validRelayMachine(id) || !validMachinePublicKey(key) {
		return collectorBootstrap{}, errUnsafe
	}
	return collectorBootstrap{id: id, key: key}, nil
}

func (b collectorBootstrap) machine() access.Machine {
	now := time.Now()
	return access.Machine{ID: b.id, Name: "Computador administrador", Key: b.key, RegisteredAt: now, LastAccess: now}
}

func (r *collectorRelay) bootstrapAllowed(ctx context.Context, id string) bool {
	return id != "" && id == r.bootstrap.id && r.transfer.store.CollectorEmpty(ctx)
}
