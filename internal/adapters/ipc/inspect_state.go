package ipc

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type InspectHooks struct {
	DBStats           func(context.Context, string) (*storage.DBStats, foundation.Code)
	RadioCurrent      func(context.Context, string, string) (*equipment.RadioReading, *equipment.RadioProfile, equipment.Code)
	ProbeStore        InspectProbeStore
	ProbeVault        equipment.Vault
	Registry          *routerssh.Registry
	Conns             func() []InspectConn
	RecordFirstSample func(deviceID, scope, source string, elapsedMS int64, at time.Time)
	AccountName       func(context.Context) string
	ActiveCompany     func(context.Context) (string, string)
	AtlasPreview      func(context.Context, string) (*InspectAtlasPreview, equipment.Code)
}

type inspectSession struct {
	owner      string
	machine    string
	profile    string
	activation string
}

type inspectState struct {
	dbStatsRunning    atomic.Bool
	probeTasks        chan inspectProbeTask
	probeJobs         map[string]inspectProbeJob
	mu                sync.Mutex
	sessions          map[string]inspectSession
	accountName       string
	currentActivation string
	companies         map[string]string
	errors            map[string]InspectDeviceError
	firstSamples      map[string]InspectFirstSample
	goldenCaptures    map[string]*inspectGoldenEntry
	audit             []InspectAuditEntry
	hooks             InspectHooks
}

func (s *Server) ensureInspect() *inspectState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inspect == nil {
		s.inspect = &inspectState{
			probeTasks:     make(chan inspectProbeTask, 4),
			probeJobs:      map[string]inspectProbeJob{},
			sessions:       map[string]inspectSession{},
			companies:      map[string]string{},
			errors:         map[string]InspectDeviceError{},
			firstSamples:   map[string]InspectFirstSample{},
			goldenCaptures: map[string]*inspectGoldenEntry{},
		}
	}
	return s.inspect
}

func AttachInspect(s *Server, hooks InspectHooks) {
	st := s.ensureInspect()
	st.mu.Lock()
	startProbe := st.hooks.Registry == nil && hooks.Registry != nil
	st.hooks = hooks
	st.mu.Unlock()
	if startProbe {
		attachInspectProbe(s, st)
	}
}
