package ipc

import (
	"context"
	"sync"
	"time"

	"infradesktop/internal/modules/foundation"
)

const collectorSmokeOp = "inspect.collector-smoke"
const collectorSmokeLifetime = 10 * time.Minute

type CollectorSmokeCheck string

const (
	SmokeSession          CollectorSmokeCheck = "session"
	SmokeEnlace           CollectorSmokeCheck = "enlace"
	SmokeEnlaceClient     CollectorSmokeCheck = "enlace-client"
	SmokeEnlaceAP         CollectorSmokeCheck = "enlace-ap"
	SmokePingDevice       CollectorSmokeCheck = "ping-device"
	SmokePingConcentrator CollectorSmokeCheck = "ping-concentrator"
	SmokePingAP           CollectorSmokeCheck = "ping-ap"
	SmokeBindStart        CollectorSmokeCheck = "bind-start"
	SmokeBindResult       CollectorSmokeCheck = "bind-result"
	SmokeEvents           CollectorSmokeCheck = "events"
	SmokeRelay            CollectorSmokeCheck = "relay"
)

type CollectorSmokeCount struct {
	Passed int `json:"passed"`
	Failed int `json:"failed"`
}

type CollectorSmokeSnapshot struct {
	StartedAt time.Time                                   `json:"started_at"`
	ExpiresAt time.Time                                   `json:"expires_at"`
	Checks    map[CollectorSmokeCheck]CollectorSmokeCount `json:"checks"`
}

type collectorSmokeScope struct{ machine, company string }

// A session is created on demand. Only operation counts are retained, and each
// session is removed on its fixed deadline even if no further requests arrive.
type collectorSmoke struct {
	mu      sync.Mutex
	windows map[collectorSmokeScope]*CollectorSmokeSnapshot
}

func (s *collectorSmoke) observe(scope collectorSmokeScope) (CollectorSmokeSnapshot, foundation.Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	window := s.windows[scope]
	if window == nil || !now.Before(window.ExpiresAt) {
		if len(s.windows) >= 32 && window == nil {
			return CollectorSmokeSnapshot{}, foundation.Busy
		}
		if s.windows == nil {
			s.windows = make(map[collectorSmokeScope]*CollectorSmokeSnapshot)
		}
		window = &CollectorSmokeSnapshot{StartedAt: now, ExpiresAt: now.Add(collectorSmokeLifetime),
			Checks: make(map[CollectorSmokeCheck]CollectorSmokeCount)}
		s.windows[scope] = window
		time.AfterFunc(collectorSmokeLifetime, func() { s.expire(scope, window) })
	}
	result := *window
	result.Checks = make(map[CollectorSmokeCheck]CollectorSmokeCount, len(window.Checks))
	for check, count := range window.Checks {
		result.Checks[check] = count
	}
	return result, foundation.OK
}

func (s *collectorSmoke) expire(scope collectorSmokeScope, window *CollectorSmokeSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.windows[scope] == window {
		delete(s.windows, scope)
	}
}

func (s *collectorSmoke) record(scope collectorSmokeScope, check CollectorSmokeCheck, passed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if window := s.windows[scope]; window != nil {
		window.record(check, passed, time.Now())
	}
}

func (s *collectorSmoke) recordRelay(machine string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for scope, window := range s.windows {
		if scope.machine == machine {
			window.record(SmokeRelay, true, now)
		}
	}
}

func (w *CollectorSmokeSnapshot) record(check CollectorSmokeCheck, passed bool, now time.Time) {
	if !now.Before(w.ExpiresAt) {
		return
	}
	count := w.Checks[check]
	if passed {
		count.Passed++
	} else {
		count.Failed++
	}
	w.Checks[check] = count
}

func (r *collectorRelay) recordSmokeReply(q Request, response Response) {
	scope := collectorSmokeScope{q.machineID, q.Profile}
	passed := response.Code == foundation.OK
	switch q.Op {
	case "pppoe.session-get":
		r.smoke.record(scope, SmokeSession, passed && hasCollectorSmokeSession(response.Data))
	case "radio.enlace":
		if check := smokeEnlaceCheck(q.Label); check != "" {
			r.smoke.record(scope, check, passed && hasCollectorSmokeEnlace(response.Data))
		}
	case "events.list":
		r.smoke.record(scope, SmokeEvents, passed)
	case "radio.start":
		if q.Radio != nil && q.Radio.Bind != nil {
			r.smoke.record(scope, SmokeBindStart, passed)
		}
	case "radio.status":
		r.recordSmokeBind(scope, response.Data)
	}
}

func smokeEnlaceCheck(entry string) CollectorSmokeCheck {
	switch entry {
	case "session":
		return SmokeEnlace
	case "client":
		return SmokeEnlaceClient
	case "access-point":
		return SmokeEnlaceAP
	default:
		return ""
	}
}

func hasCollectorSmokeSession(data *Data) bool {
	return data != nil && data.PPPoE != nil && len(data.PPPoE.Rows) == 1
}

func hasCollectorSmokeEnlace(data *Data) bool {
	return data != nil && data.Radio != nil && data.Radio.Enlace != nil
}

func (r *collectorRelay) recordSmokeBind(scope collectorSmokeScope, data *Data) {
	if data == nil || data.Radio == nil || data.Radio.Job == nil {
		return
	}
	job := data.Radio.Job
	if job.CPEBindStage != "" && job.State != "RUNNING" {
		r.smoke.record(scope, SmokeBindResult, job.State == "SUCCEEDED")
	}
}

func (s *Server) handleCollectorSmoke(ctx context.Context, uid uint32, q Request) Response {
	if s.collector == nil {
		return inspectError(q, foundation.Unavailable)
	}
	session, ok := s.collectorInspectSession(ctx, uid, q, s.ensureInspect())
	if !ok || session.profile == "" {
		return inspectError(q, foundation.Unauthenticated)
	}
	snapshot, code := s.collector.smoke.observe(collectorSmokeScope{session.machine, session.profile})
	if code != foundation.OK {
		return inspectError(q, code)
	}
	return s.inspectResponse(q, &InspectView{CollectorSmoke: &snapshot})
}

func (c *InspectClient) CollectorSmoke(ctx context.Context) (CollectorSmokeSnapshot, foundation.Code) {
	r := c.authCall(ctx, Request{Op: collectorSmokeOp, Inspect: &InspectInput{}})
	if r.Code != foundation.OK {
		return CollectorSmokeSnapshot{}, r.Code
	}
	if r.Data == nil || r.Data.Inspect == nil || r.Data.Inspect.CollectorSmoke == nil {
		return CollectorSmokeSnapshot{}, foundation.Unavailable
	}
	return *r.Data.Inspect.CollectorSmoke, foundation.OK
}
