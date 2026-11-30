package terminal

import "time"

type AuditKind string

const (
	Opened       AuditKind = "open"
	Command      AuditKind = "command"
	Unrecognized AuditKind = "unrecognized"
	Closed       AuditKind = "close"
)

type Receipt struct {
	Kind     AuditKind
	At       time.Time
	Operator string
	Computer string
	User     string
	Line     string
	Duration time.Duration
	Reason   string
}

const (
	Category = "terminal"
	Event    = "TERMINAL_ACTIVITY"
)
