//go:build !linux

package ipc

import "infradesktop/internal/modules/pulse"

type processMetricSampler struct{}

func (p *processMetricSampler) sample(_ string) pulse.ServerResources {
	return pulse.ServerResources{}
}
