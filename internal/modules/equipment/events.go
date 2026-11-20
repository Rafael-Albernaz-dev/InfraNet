package equipment

import (
	"context"
	"time"
)

const (
	EventMaxLimit        = 500
	EventPeriod24h       = "24h"
	EventPeriod7d        = "7d"
	EventPeriod30d       = "30d"
	EventPeriod1y        = "1y"
	EventSourceCollector = "collector"
	EventSourceRouterLog = "router_log"
	EventSourceInferred  = "inferred"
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

type EventQuery struct {
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
	DeviceID string `json:"device_id,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Source   string `json:"source,omitempty"`
	Offset   int    `json:"offset,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type EventRow struct {
	DeviceID string `json:"device_id"`
	Device   string `json:"device"`
	Kind     string `json:"kind"`
	Subject  string `json:"subject"`
	Started  string `json:"started_at"`
	Ended    string `json:"ended_at"`
	Before   string `json:"before"`
	After    string `json:"after"`
	Reason   string `json:"reason"`
	Source   string `json:"source"`
}

type EventDevice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type EventsInput struct {
	Period   string `json:"period,omitempty"`
	DeviceID string `json:"device_id,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Source   string `json:"source,omitempty"`
	Offset   int    `json:"offset,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type EventsView struct {
	Rows    []EventRow    `json:"rows"`
	Total   int           `json:"total"`
	More    bool          `json:"more,omitempty"`
	At      string        `json:"at,omitempty"`
	Devices []EventDevice `json:"devices,omitempty"`
}

type EventsStore interface {
	ListEvents(context.Context, string, EventQuery) ([]EventRow, int, Code)
}
