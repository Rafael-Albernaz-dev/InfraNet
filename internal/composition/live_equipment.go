package composition

import (
	"context"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

func composeLiveEquipment(
	server *ipc.Server, service *access.Service, store *storage.Store, provider vault.Provider,
	registry ...*routerssh.Registry,
) *equipment.Service {
	var reg *routerssh.Registry
	if len(registry) > 0 {
		reg = registry[0]
	}
	ping := composePulse(server.StartBackground, service, store)
	server.StartBackground(func(ctx context.Context) { store.MaintainMonitoring(ctx, service.ActiveProfile) })
	server.StartBackground(func(ctx context.Context) { store.MaintainEventRecords(ctx, service.ActiveProfile) })
	server.StartBackground(func(ctx context.Context) { store.MaintainEventDetectors(ctx, service.ActiveProfile) })
	return composeEquipment(service, store, provider, ping, nil, equipmentHost{start: server.StartBackground, registry: reg})
}
