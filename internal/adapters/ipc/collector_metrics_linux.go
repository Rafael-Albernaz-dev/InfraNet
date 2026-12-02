//go:build linux

package ipc

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"infradesktop/internal/modules/pulse"
)

type processMetricSampler struct {
	mu       sync.Mutex
	lastTick int64
	lastAt   time.Time
	lastCPU  float64
}

func (p *processMetricSampler) sample(stateDir string) pulse.ServerResources {
	return pulse.ServerResources{
		CPUPercent:    p.cpuPercent(),
		MemoryBytes:   readProcessRSS(),
		DiskFreeBytes: readDiskFree(stateDir),
	}
}

func (p *processMetricSampler) cpuPercent() float64 {
	ticks, ok := readProcessCPUTicks()
	if !ok {
		return 0
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.lastAt.IsZero() {
		elapsed := now.Sub(p.lastAt).Seconds()
		if elapsed >= 0.25 && ticks >= p.lastTick {
			const clkTck = 100.0
			p.lastCPU = float64(ticks-p.lastTick) / clkTck / elapsed * 100.0
			p.lastTick, p.lastAt = ticks, now
		}
		return p.lastCPU
	}
	p.lastTick, p.lastAt = ticks, now
	return 0
}

func readProcessCPUTicks() (int64, bool) {
	raw, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0, false
	}
	text := string(raw)
	closeIdx := strings.LastIndexByte(text, ')')
	if closeIdx < 0 || closeIdx+2 >= len(text) {
		return 0, false
	}
	fields := strings.Fields(text[closeIdx+2:])
	if len(fields) < 13 {
		return 0, false
	}
	utime, err1 := strconv.ParseInt(fields[11], 10, 64)
	stime, err2 := strconv.ParseInt(fields[12], 10, 64)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return utime + stime, true
}

func readProcessRSS() int64 {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "VmRSS:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			if kb, err := strconv.ParseInt(fields[1], 10, 64); err == nil {
				return kb * 1024
			}
		}
	}
	return 0
}

func readDiskFree(dir string) int64 {
	if dir == "" {
		return 0
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0
	}
	return int64(st.Bavail) * int64(st.Bsize)
}
