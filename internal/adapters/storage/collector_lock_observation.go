package storage

import (
	"log"
	"runtime"
	"strings"
	"sync"
	"time"
)

const slowCompanyLock = 200 * time.Millisecond

type companyLockWindow struct {
	start       time.Time
	count, slow uint64
	max         time.Duration
}

var collectorLockStats struct {
	sync.Mutex
	window companyLockWindow
}

func observedCompanyUnlock(lock *sync.Mutex) func() {
	acquired := time.Now()
	return func() {
		duration := time.Since(acquired)
		lock.Unlock()
		if duration > slowCompanyLock {
			log.Printf("collector event=company_lock_slow operation=%s held_ms=%.3f",
				companyLockOperation(), float64(duration)/float64(time.Millisecond))
		}
		recordCompanyLockDuration(duration, time.Now())
	}
}

func companyLockOperation() string {
	var pcs [20]uintptr
	n := runtime.Callers(2, pcs[:])
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		const prefix = "infradesktop/internal/adapters/storage.(*Store)."
		if name, ok := strings.CutPrefix(frame.Function, prefix); ok && name != "" {
			if first := name[0]; first >= 'A' && first <= 'Z' {
				return name
			}
		}
		if !more {
			return "storage"
		}
	}
}

func recordCompanyLockDuration(duration time.Duration, now time.Time) {
	collectorLockStats.Lock()
	window := &collectorLockStats.window
	if window.start.IsZero() {
		window.start = now
	}
	window.count++
	if duration > slowCompanyLock {
		window.slow++
	}
	window.max = max(window.max, duration)
	if now.Sub(window.start) < time.Minute {
		collectorLockStats.Unlock()
		return
	}
	report := *window
	*window = companyLockWindow{start: now}
	collectorLockStats.Unlock()
	log.Printf("collector event=company_lock_summary count=%d over_200_ms=%d max_ms=%.3f",
		report.count, report.slow, float64(report.max)/float64(time.Millisecond))
}
