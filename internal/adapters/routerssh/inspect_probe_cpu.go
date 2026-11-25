package routerssh

import (
	"context"
	"strconv"
	"strings"
	"time"

	"infradesktop/internal/modules/equipment"
)

type inspectCPUSample struct {
	value *int
	end   time.Time
}

func runInventoryProbe(ctx context.Context, mc *managedConn, name, command string, started time.Time) ProbeResult {
	before := readInspectCPU(ctx, mc)
	sampling, cancel := context.WithCancel(ctx)
	defer cancel()
	during := make(chan inspectCPUSample, 1)
	go func() { during <- readInspectCPU(sampling, mc) }()
	result := runInspectProbe(ctx, mc, name, command, started)
	finished := time.Now()
	cancel()
	sample := <-during
	result.CPUBefore = before.value
	if !sample.end.After(finished) {
		result.CPUDuring = sample.value
	}
	return result
}

func readInspectCPU(ctx context.Context, mc *managedConn) inspectCPUSample {
	sampleCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	const command = ":put [/system resource get cpu-load]"
	// ignored: diagnostics never leave the adapter and a failed sample is absent.
	out, _, code, err := runOnManagedConn(sampleCtx, mc, command, &outputBudget{limit: 64})
	sample := inspectCPUSample{end: time.Now()}
	if err != nil || code != equipment.OK {
		return sample
	}
	value, err := strconv.Atoi(strings.TrimSpace(out))
	if err == nil && value >= 0 && value <= 100 {
		sample.value = &value
	}
	return sample
}
