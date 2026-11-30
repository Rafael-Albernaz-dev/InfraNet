package composition

import (
	"context"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/cfgbackup"
)

func composeConfig(
	server *ipc.Server, auth *access.Service, store *storage.Store, provider vault.Provider,
	registry ...*routerssh.Registry,
) {
	var reg *routerssh.Registry
	if len(registry) > 0 {
		reg = registry[0]
	}
	service := newConfig(auth, store, provider, reg)
	server.AttachConfig(service)
	server.StartBackground(func(ctx context.Context) {
		service.Run(ctx, func() (string, bool) { return auth.ActiveProfile(ctx) })
	})
}

func newConfig(auth *access.Service, store *storage.Store, provider vault.Provider, registry *routerssh.Registry) *cfgbackup.Service {
	return cfgbackup.New(auth, store, vault.New(provider), routerssh.Adapter{Registry: registry}, configurationFiles(), equipmentIDs{})
}
