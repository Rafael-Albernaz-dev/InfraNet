package pulse

import "time"

const (
	EventReadFailing = "READ_FAILING"

	ReadTimeout ReadFault = "timeout"

	ReadFailConsecutiveThreshold = 3
	ReadFailWindowThreshold      = 10
	ReadFailWindow               = 12 * time.Hour
	ReadHealthCoverageWindow     = 24 * time.Hour
)

type ReadHealthStatus string

const (
	ReadHealthOK       ReadHealthStatus = "ok"
	ReadHealthFailing  ReadHealthStatus = "failing"
	ReadHealthNoAccess ReadHealthStatus = "no_access"
	ReadHealthOffline  ReadHealthStatus = "offline"
	ReadHealthPingOnly ReadHealthStatus = "ping_only"
)

type ReadAttempt struct {
	At                 time.Time
	Success            bool
	Fault              ReadFault
	DurationMS         int64
	CredentialRevision uint64
}

type CoverageWindow struct {
	Expected  int64 `json:"expected"`
	Found     int64 `json:"found"`
	Successes int64 `json:"successes"`
	Gaps      int64 `json:"gaps"`
}

func (w CoverageWindow) SuccessPercent() float64 {
	return CoveragePercent(w.Successes, w.Expected)
}

type ServerResources struct {
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryBytes   int64   `json:"memory_bytes"`
	DBBytes       int64   `json:"db_bytes"`
	DiskFreeBytes int64   `json:"disk_free_bytes"`
}

type DeviceReadHealth struct {
	DeviceID          string           `json:"device_id"`
	Name              string           `json:"name"`
	Role              string           `json:"role"`
	Status            ReadHealthStatus `json:"status"`
	LastReadAt        string           `json:"last_read_at"`
	Success24hPct     float64          `json:"success_24h_pct"`
	HasSuccess24h     bool             `json:"has_success_24h"`
	PingOnly          bool             `json:"ping_only"`
	Gaps24h           int64            `json:"gaps_24h"`
	HasGaps24h        bool             `json:"has_gaps_24h"`
	CommonError       ReadFault        `json:"common_error"`
	CommonErrorCount  int              `json:"common_error_count"`
	CommonErrorWindow string           `json:"common_error_window"`
	SlowestMS         int64            `json:"slowest_ms"`
}

type GapReasons struct {
	NoSamples   int64 `json:"no_samples"`
	Offline     int64 `json:"offline"`
	ReadFailing int64 `json:"read_failing"`
	Unknown     int64 `json:"unknown"`
}

type CollectorHealth struct {
	GapReasons    GapReasons         `json:"gap_reasons"`
	MeasuredAt    string             `json:"measured_at"`
	Ping24h       CoverageWindow     `json:"ping_24h"`
	Metric24h     CoverageWindow     `json:"metric_24h"`
	ExplainedGaps int64              `json:"explained_gaps"`
	FailingCount  int                `json:"failing_count"`
	NoAccessCount int                `json:"no_access_count"`
	OfflineCount  int                `json:"offline_count"`
	QueuePending  int                `json:"queue_pending"`
	SlowestMS     int64              `json:"slowest_ms"`
	SlowestDevice string             `json:"slowest_device"`
	Server        ServerResources    `json:"server"`
	Devices       []DeviceReadHealth `json:"devices"`
}

// ShouldIgnoreReadFailure returns true when read failures must not be counted
// because the device is offline (no ping) or the collector has no network.
func ShouldIgnoreReadFailure(state State, net Network) bool {
	return state == Offline || net == NoResponse
}

// IsAuthRefused reports faults that must stop retrying until credentials change.
func IsAuthRefused(fault ReadFault) bool {
	return terminalReadFault(fault)
}

// EvaluateReadFailing reports whether repeated read failures crossed the event threshold.
func EvaluateReadFailing(consecutive, windowFailures int) bool {
	return consecutive >= ReadFailConsecutiveThreshold || windowFailures >= ReadFailWindowThreshold
}

// SampleCoverageSlots mirrors packaging/linux/measure-collector slot alignment.
func SampleCoverageSlots(start, end, cadence int64) (first, after, slots int64) {
	if cadence <= 0 || end <= start {
		return 0, 0, 0
	}
	first = ((start + cadence - 1) / cadence) * cadence
	after = (end / cadence) * cadence
	if after > first {
		slots = (after - first) / cadence
	}
	return first, after, slots
}

func CoveragePercent(successes, expected int64) float64 {
	if expected <= 0 {
		return 0
	}
	return float64(successes) * 100 / float64(expected)
}
