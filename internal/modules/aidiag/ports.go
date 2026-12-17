package aidiag

import (
	"context"
	"time"

	"infradesktop/internal/modules/equipment"
)

type PseudonymStore interface {
	LookupOrCreate(ctx context.Context, companyID string, kind EntityKind, realValue string) (string, error)
	Resolve(ctx context.Context, companyID, alias string) (string, bool, error)
	ListCompanyAliases(ctx context.Context, companyID string) (map[string]string, error)
}

type AuditStore interface {
	RecordQuery(ctx context.Context, record AuditRecord) error
	ListQueries(ctx context.Context, companyID string, limit int) ([]AuditRecord, error)
	ListQueryReads(ctx context.Context, companyID, queryID string) ([]AuditRecord, error)
}

type LiveRateLimiter interface {
	AllowLiveRead(ctx context.Context, companyID, deviceID string, cfg RateLimitConfig, now time.Time) (bool, string, error)
}

type StoredEvent struct {
	State    equipment.EventState
	Kind     string
	DeviceID string
	At       string
	EndedAt  string
	Login    string
	Reason   string
	Count    uint64
}

type StoredHealth struct {
	DeviceID   string
	Model      string
	Version    string
	Uptime     string
	LastReboot string
	CPU        *int
	Counts     map[string]int
}

type StoredPPPoESession struct {
	Blocked                                  bool
	Download, Upload                         *equipment.PPRate
	DownloadLimit, UploadLimit               string
	ProfileDownloadLimit, ProfileUploadLimit string
	AccessPoint                              string
	Client                                   string
	DeviceID                                 string
	Login                                    string
	Address                                  string
	CallerID                                 string
	Uptime                                   string
	Profile                                  string
	State                                    string
}

type StoredPresence struct {
	DeviceID  string
	State     string
	Since     string
	LatencyMS float64
	Active    bool
}

type NetworkReader interface {
	ListDevices(ctx context.Context, companyID string) ([]equipment.Device, Code)
	ListEvents(ctx context.Context, companyID, deviceID string, since time.Duration, kind string) ([]StoredEvent, Code)
	ListLog(ctx context.Context, companyID, deviceID string, since time.Duration, category string, problems bool) ([]equipment.LogRow, Code)
	ReadHealth(ctx context.Context, companyID, deviceID string) (*StoredHealth, Code)
	ListPPPoESessions(ctx context.Context, companyID, deviceID string) ([]StoredPPPoESession, Code)
	ListPresence(ctx context.Context, companyID string) ([]StoredPresence, Code)
	RunLiveCommand(ctx context.Context, companyID, deviceID string, spec LiveCommandSpec) (string, Code)
}
