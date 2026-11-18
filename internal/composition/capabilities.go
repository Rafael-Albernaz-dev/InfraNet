package composition

import (
	"context"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"os"
)

func mountCapabilities(server *ipc.Server, service *access.Service, store *storage.Store) {
	provider := vault.Provider(vault.Systemd)
	if path := os.Getenv("INFRADESKTOP_DEV_VAULT_KEY"); path != "" && devVaultEnabled == "true" {
		provider = func() ([]byte, error) { return vault.ReadKey(path) }
	}
	registry := routerssh.NewRegistry()
	server.StartBackground(func(ctx context.Context) {
		<-ctx.Done()
		registry.Close()
	})
	ipc.AttachEquipment(server, composeLiveEquipment(server, service, store, provider, registry))
	composeConfig(server, service, store, provider, registry)
}
