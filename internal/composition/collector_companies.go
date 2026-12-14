package composition

import (
	"context"
	"log"
	"sync"
	"time"

	"infradesktop/internal/adapters/atlasclient"
	"infradesktop/internal/adapters/icmpprobe"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/adapters/vault"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/inventory"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/modules/radio"
)

type collectorCompany string

func (c collectorCompany) ActiveProfile(ctx context.Context) (string, bool) {
	return string(c), ctx.Err() == nil
}

type companyRounds struct {
	ping   *pulse.Collector
	live   *pulse.ReadCollector
	cancel context.CancelFunc
	done   <-chan struct{}
}

type collectorRounds struct {
	mu        sync.RWMutex
	companies map[string]companyRounds
}

func (r *collectorRounds) company(id string) companyRounds {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.companies[id]
}

func (r *collectorRounds) Snapshot(id string, now time.Time) (pulse.Snapshot, bool) {
	if company := r.company(id); company.ping != nil {
		return company.ping.Snapshot(id, now)
	}
	return pulse.Snapshot{}, false
}

func (r *collectorRounds) PendingCount(id string) int {
	if company := r.company(id); company.live != nil {
		return company.live.PendingCount()
	}
	return 0
}

type collectorLive struct{ rounds *collectorRounds }

func (l collectorLive) Snapshot(id string, now time.Time) (map[string]pulse.DeviceReading, bool) {
	if company := l.rounds.company(id); company.live != nil {
		return company.live.Snapshot(id, now)
	}
	return nil, false
}

func (l collectorLive) APStationSignals(profile string, stations []equipment.APStation, now time.Time) []equipment.APStationSignal {
	if company := l.rounds.company(profile); company.live != nil {
		return company.live.APStationSignals(profile, stations, now)
	}
	return nil
}

func (l collectorLive) OpenAPRegistration(ctx context.Context, profile, id string) (*equipment.RadioReading, equipment.Code) {
	if company := l.rounds.company(profile); company.live != nil {
		return company.live.OpenAPRegistration(ctx, profile, id)
	}
	return nil, equipment.APRegistrationUnreachable
}

type companyRoundStarter func(context.Context, *storage.Store, collectorCompany) companyRounds

func (r *collectorRounds) run(ctx context.Context, store *storage.Store, start companyRoundStarter) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	defer func() {
		for _, rounds := range r.companies {
			rounds.cancel()
		}
		for _, rounds := range r.companies {
			<-rounds.done
		}
	}()
	for ctx.Err() == nil {
		state, code := store.Read(ctx)
		if code == access.OK {
			r.reconcile(ctx, store, state, start)
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}

func (r *collectorRounds) reconcile(ctx context.Context, store *storage.Store, state access.State,
	start companyRoundStarter,
) {
	active := make(map[string]bool, len(state.Companies))
	if state.Account != nil && !state.CollectionPaused {
		for _, company := range state.Companies {
			active[company.ID] = true
		}
	}
	for id, rounds := range r.companies {
		if !active[id] {
			rounds.cancel()
			<-rounds.done
			r.mu.Lock()
			delete(r.companies, id)
			r.mu.Unlock()
		}
	}
	for id := range active {
		if r.company(id).done != nil {
			continue
		}
		unit, err := store.OpenCollectionCompany(ctx, id)
		if err != nil {
			log.Printf("collector event=company_open_failed company=%s", id)
			continue
		}
		rounds := start(ctx, unit, collectorCompany(id))
		r.mu.Lock()
		r.companies[id] = rounds
		r.mu.Unlock()
	}
}

type companyCollection struct {
	auth         *access.Service
	provider     vault.Provider
	registry     *routerssh.Registry
	interactive  *inventory.Service
	limits       collectionLimits
	atlasHistory *atlasclient.CallHistory
	enlace       *radio.SharedEnlaceState
}

func (c companyCollection) start(ctx context.Context, store *storage.Store, profile collectorCompany) companyRounds {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	var jobs []func(context.Context)
	start := func(run func(context.Context)) { jobs = append(jobs, run) }
	start(func(ctx context.Context) { store.MaintainMonitoring(ctx, profile.ActiveProfile) })
	start(func(ctx context.Context) { store.MaintainEventRecords(ctx, profile.ActiveProfile) })
	start(func(ctx context.Context) { store.MaintainEventDetectors(ctx, profile.ActiveProfile) })
	inv := newInventory(c.auth, store, c.provider, c.registry)
	inv.Epoch, inv.Origin = c.interactive.Epoch, c.interactive.Origin
	ping := composePulseWithProber(start, profile, store, limitedCollectorPing{slots: c.limits.ping})
	inv.Pulse = ping
	host := equipmentHost{start: start, registry: c.registry, limits: c.limits}
	rad := radio.NewWithEnlaceState(inv, c.enlace)
	live := startEquipmentRounds(host, liveInventory{access: profile, store: store}, vault.New(c.provider), ping, inv, rad)
	inv.Live = live
	config := newConfig(c.auth, store, c.provider, c.registry)
	start(func(ctx context.Context) {
		config.Run(ctx, func() (string, bool) { return profile.ActiveProfile(ctx) })
	})
	atlasWorker := atlasclient.NewWorker(atlasclient.WorkerConfig{
		Company:          string(profile),
		CollectorVersion: ipc.ProductVersion,
		Store:            store,
		Vault:            vault.New(c.provider),
		History:          c.atlasHistory,
		Pulse:            ping,
		LiveRead:         live,
	})
	start(atlasWorker.Run)
	for _, run := range jobs {
		workers.Add(1)
		go func() { defer workers.Done(); run(ctx) }()
	}
	done := make(chan struct{})
	go func() { workers.Wait(); close(done) }()
	return companyRounds{ping, live, cancel, done}
}

type collectionLimits struct {
	ping, dial, contact, registration chan struct{}
}

type limitedCollectorPing struct {
	slots chan struct{}
	probe icmpprobe.Probe
}

func (p limitedCollectorPing) Probe(ctx context.Context, address string) pulse.Outcome {
	return p.ProbeSample(ctx, address).Outcome
}

func (p limitedCollectorPing) ProbeSample(ctx context.Context, address string) pulse.Sample {
	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
		return p.probe.ProbeSample(ctx, address)
	case <-ctx.Done():
		return pulse.Sample{Outcome: pulse.ProbeUnavailable}
	}
}
