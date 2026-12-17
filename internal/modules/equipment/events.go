package equipment

import (
	"context"
	"time"
)

const (
	EventMaxLimit          = 500
	EventPeriod24h         = "24h"
	EventPeriod7d          = "7d"
	EventPeriod30d         = "30d"
	EventPeriod1y          = "1y"
	EventSourceCollector   = "collector"
	EventSourceRouterLog   = "router_log"
	EventSourceInferred    = "inferred"
	EventSourceTerminal    = "terminal"
	EventCPEIPChanged      = "CPE_IP_CHANGED"
	EventCPETransferred    = "CPE_TRANSFERRED"
	EventCPELinkCorrected  = "CPE_LINK_CORRECTED"
	EventCPEKeyAccepted    = "CPE_KEY_ACCEPTED"
	EventCPEAuthRefused    = "CPE_AUTH_REFUSED"
	EventCPELinkedByMAC    = "CPE_LINKED_BY_MAC"
	EventReasonMaintenance = "in_maintenance"

	LogMaxLimit  = 500
	LogPeriod1h  = "1h"
	LogPeriod24h = "24h"
	LogPeriod7d  = "7d"
	LogPeriod30d = "30d"
	LogPeriod90d = "90d"
)

type LogLine struct {
	ID      uint64
	At      time.Time
	Topics  string
	Message string
}

type DeviceLog struct {
	Lines   []LogLine
	MaxID   uint64
	Limited bool
}

type EventSeverity string

const (
	EventCritical EventSeverity = "critical"
	EventMedium   EventSeverity = "medium"
	EventLow      EventSeverity = "low"
)

type EventState string

const (
	EventOpen   EventState = "open"
	EventClosed EventState = "closed"
	EventPoint  EventState = "point"
)

type EventCounts struct {
	Critical int `json:"critical"`
	Medium   int `json:"medium"`
	Low      int `json:"low"`
	Open     int `json:"open"`
}

type EventQuery struct {
	From        string          `json:"from,omitempty"`
	To          string          `json:"to,omitempty"`
	DeviceID    string          `json:"device_id,omitempty"`
	Kind        string          `json:"kind,omitempty"`
	Source      string          `json:"source,omitempty"`
	Priority    []EventSeverity `json:"priority,omitempty"`
	OpenOnly    bool            `json:"open_only,omitempty"`
	HideGrouped bool            `json:"-"`
	EventID     string          `json:"event_id,omitempty"`
	Offset      int             `json:"offset,omitempty"`
	Limit       int             `json:"limit,omitempty"`
	Subject     string          `json:"subject,omitempty"`
}

type EventEvidence struct {
	At      string `json:"at"`
	Source  string `json:"source"`
	Summary string `json:"summary"`
}

type EventOccurrence struct {
	Started string `json:"started_at"`
	Ended   string `json:"ended_at"`
	Before  string `json:"before"`
	After   string `json:"after"`
}

type EventRow struct {
	ReasonText     string            `json:"reason_text,omitempty"`
	Confidence     string            `json:"confidence,omitempty"`
	Earlier        []EventOccurrence `json:"earlier,omitempty"`
	LogAvailable   bool              `json:"log_available,omitempty"`
	ID             string            `json:"event_id,omitempty"`
	Type           string            `json:"type,omitempty"`
	Severity       EventSeverity     `json:"severity,omitempty"`
	SeverityReason string            `json:"severity_reason,omitempty"`
	State          EventState        `json:"state,omitempty"`
	Clients        *int              `json:"clients"`
	ClientsBasis   string            `json:"clients_basis,omitempty"`
	SubjectKind    string            `json:"subject_kind,omitempty"`
	LastSeen       string            `json:"last_seen_at,omitempty"`
	Evidence       []EventEvidence   `json:"evidence,omitempty"`
	CPEProof       *CPEEventProof    `json:"-"`
	DeviceID       string            `json:"device_id"`
	Device         string            `json:"device"`
	Kind           string            `json:"kind"`
	Subject        string            `json:"subject"`
	Started        string            `json:"started_at"`
	Ended          string            `json:"ended_at"`
	Before         string            `json:"before"`
	After          string            `json:"after"`
	Reason         string            `json:"reason"`
	Source         string            `json:"source"`
	Count          int               `json:"count,omitempty"`
}

// CPEEventProof identifies the stored evidence that must still be current when
// the event and the new key are committed together.
type CPEEventProof struct {
	Concentrator, Observation, LinkScope, Login, WLAN, AP string
}

type LogRow struct {
	DeviceID string `json:"device_id,omitempty"`
	Device   string `json:"device,omitempty"`
	At       string `json:"at"`
	LastAt   string `json:"last_at"`
	Topics   string `json:"topics,omitempty"`
	Category string `json:"category"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Event    string `json:"event"`
	Repeat   int    `json:"repeat"`
	Own      bool   `json:"own,omitempty"`
}

type LogQuery struct {
	DeviceID string `json:"device_id,omitempty"`
	Category string `json:"category,omitempty"`
	Problems bool   `json:"problems,omitempty"`
	Login    string `json:"login,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Offset   int    `json:"offset,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type LogInput struct {
	DeviceID string `json:"device_id,omitempty"`
	Category string `json:"category,omitempty"`
	Problems bool   `json:"problems,omitempty"`
	Login    string `json:"login,omitempty"`
	Period   string `json:"period,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	Offset   int    `json:"offset,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type LogView struct {
	Rows  []LogRow `json:"rows"`
	Total int      `json:"total"`
	More  bool     `json:"more,omitempty"`
	At    string   `json:"at,omitempty"`
}

type EventDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type EventsInput struct {
	Period   string          `json:"period,omitempty"`
	DeviceID string          `json:"device_id,omitempty"`
	Kind     string          `json:"kind,omitempty"`
	Source   string          `json:"source,omitempty"`
	Priority []EventSeverity `json:"priority,omitempty"`
	OpenOnly bool            `json:"open_only,omitempty"`
	EventID  string          `json:"event_id,omitempty"`
	Offset   int             `json:"offset,omitempty"`
	Limit    int             `json:"limit,omitempty"`
	Subject  string          `json:"subject,omitempty"`
}

type EventsView struct {
	Rows    []EventRow    `json:"rows"`
	Total   int           `json:"total"`
	More    bool          `json:"more,omitempty"`
	At      string        `json:"at,omitempty"`
	Counts  *EventCounts  `json:"counts,omitempty"`
	Devices []EventDevice `json:"devices,omitempty"`
}

type EventsStore interface {
	ListEvents(context.Context, string, EventQuery) ([]EventRow, int, Code)
}

type DeviceLogStore interface {
	ListDeviceLog(context.Context, string, LogQuery) ([]LogRow, int, Code)
}

type DeviceLogReader interface {
	ReadDeviceLog(context.Context, string, string) Code
}
