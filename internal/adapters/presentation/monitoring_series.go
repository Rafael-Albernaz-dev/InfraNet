package presentation

import (
	"context"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/monitoring"
)

type MonitoringSeriesResult struct {
	Code       string                   `json:"code"`
	Profile    string                   `json:"profile_id"`
	Activation string                   `json:"activation_id"`
	Data       *monitoring.SeriesResult `json:"data,omitempty"`
}

type MonitoringInterfacesResult struct {
	Code       string                       `json:"code"`
	Profile    string                       `json:"profile_id"`
	Activation string                       `json:"activation_id"`
	Data       *monitoring.InterfacesResult `json:"data,omitempty"`
}

type MonitoringAvailabilityResult struct {
	Code       string                         `json:"code"`
	Profile    string                         `json:"profile_id"`
	Activation string                         `json:"activation_id"`
	Data       *monitoring.AvailabilityResult `json:"data,omitempty"`
}

type MonitoringAPCapacityResult struct {
	Code       string                       `json:"code"`
	Profile    string                       `json:"profile_id"`
	Activation string                       `json:"activation_id"`
	Data       *monitoring.APCapacityResult `json:"data,omitempty"`
}

type MonitoringLogAnalysisResult struct {
	Code       string                        `json:"code"`
	Profile    string                        `json:"profile_id"`
	Activation string                        `json:"activation_id"`
	Data       *monitoring.LogAnalysisResult `json:"data,omitempty"`
}

func (a *App) callMonitoring(
	profile, activation, op string, in ipc.MonitoringSeriesInput,
) (string, *ipc.MonitoringSeriesView) {
	ctx, cancel := context.WithTimeout(context.Background(), ipc.Budget)
	defer cancel()
	r := a.callBinding(ctx, ipcRequest{
		Op:                 op,
		ExpectedProfile:    profile,
		ExpectedActivation: activation,
		Monitoring:         &in,
	})
	if r.Data != nil {
		return string(r.Code), r.Data.Monitoring
	}
	return string(r.Code), nil
}

func (a *App) MonitoringSeries(profile, activation string, in ipc.MonitoringSeriesInput) MonitoringSeriesResult {
	code, view := a.callMonitoring(profile, activation, "monitoring.series", in)
	out := MonitoringSeriesResult{Code: code, Profile: profile, Activation: activation}
	if view != nil {
		out.Data = view.Series
	}
	return out
}

func (a *App) MonitoringInterfaces(profile, activation, deviceID string) MonitoringInterfacesResult {
	code, view := a.callMonitoring(profile, activation, "monitoring.interfaces", ipc.MonitoringSeriesInput{DeviceID: deviceID})
	out := MonitoringInterfacesResult{Code: code, Profile: profile, Activation: activation}
	if view != nil {
		out.Data = view.Interfaces
	}
	return out
}

func (a *App) MonitoringAvailability(profile, activation, deviceID string) MonitoringAvailabilityResult {
	code, view := a.callMonitoring(profile, activation, "monitoring.availability", ipc.MonitoringSeriesInput{DeviceID: deviceID})
	out := MonitoringAvailabilityResult{Code: code, Profile: profile, Activation: activation}
	if view != nil {
		out.Data = view.Availability
	}
	return out
}

func (a *App) MonitoringAPCapacity(profile, activation, deviceID, window string) MonitoringAPCapacityResult {
	in := ipc.MonitoringSeriesInput{DeviceID: deviceID, Window: window}
	code, view := a.callMonitoring(profile, activation, "monitoring.ap-capacity", in)
	out := MonitoringAPCapacityResult{Code: code, Profile: profile, Activation: activation}
	if view != nil {
		out.Data = view.APCapacity
	}
	return out
}

func (a *App) MonitoringLogAnalysis(profile, activation, deviceID, period string) MonitoringLogAnalysisResult {
	in := ipc.MonitoringSeriesInput{DeviceID: deviceID, Period: period}
	code, view := a.callMonitoring(profile, activation, "monitoring.log-analysis", in)
	out := MonitoringLogAnalysisResult{Code: code, Profile: profile, Activation: activation}
	if view != nil {
		out.Data = view.LogAnalysis
	}
	return out
}
