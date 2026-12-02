package aidiag

import (
	"sync"
	"time"
)

// RateLimiter enforces per-device and per-company sliding-window limits for live reads.
type RateLimiter struct {
	mu      sync.Mutex
	cfg     RateLimitConfig
	now     func() time.Time
	devices map[string][]time.Time
	company map[string][]time.Time
}

func NewRateLimiter(cfg RateLimitConfig, now func() time.Time) *RateLimiter {
	def := DefaultRateLimitConfig()
	if cfg.PerDevicePerMinute <= 0 {
		cfg.PerDevicePerMinute = def.PerDevicePerMinute
	}
	if cfg.PerCompanyPerMinute <= 0 {
		cfg.PerCompanyPerMinute = def.PerCompanyPerMinute
	}
	if cfg.Window <= 0 {
		cfg.Window = def.Window
	}
	if now == nil {
		now = time.Now
	}
	return &RateLimiter{
		cfg:     cfg,
		now:     now,
		devices: map[string][]time.Time{},
		company: map[string][]time.Time{},
	}
}

func (r *RateLimiter) Allow(companyID, deviceID string) (bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.now()
	cutoff := t.Add(-r.cfg.Window)
	devKey := companyID + "\x00" + deviceID
	devHits := pruneWindow(r.devices[devKey], cutoff)
	compHits := pruneWindow(r.company[companyID], cutoff)
	if len(devHits) >= r.cfg.PerDevicePerMinute {
		r.devices[devKey] = devHits
		r.company[companyID] = compHits
		return false, "limite por minuto do equipamento atingido"
	}
	if len(compHits) >= r.cfg.PerCompanyPerMinute {
		r.devices[devKey] = devHits
		r.company[companyID] = compHits
		return false, "limite por minuto da empresa atingido"
	}
	r.devices[devKey] = append(devHits, t)
	r.company[companyID] = append(compHits, t)
	return true, ""
}

func pruneWindow(hits []time.Time, cutoff time.Time) []time.Time {
	keep := hits[:0]
	for _, ts := range hits {
		if ts.After(cutoff) {
			keep = append(keep, ts)
		}
	}
	return keep
}
