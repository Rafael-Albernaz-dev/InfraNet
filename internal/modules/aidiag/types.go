// Package aidiag defines domain types, authorization rules, closed read-only
// command policy, rate limits, and ports for the product AI diagnostic MCP.
package aidiag

import (
	"time"

	"infradesktop/internal/modules/access"
)

type Provider string

const (
	ProviderClaude Provider = "claude"
	ProviderCodex  Provider = "codex"
	ProviderAgy    Provider = "agy"
)

type EntityKind string

const (
	KindClient    EntityKind = "cliente"
	KindDevice    EntityKind = "equip"
	KindIP        EntityKind = "ip"
	KindMAC       EntityKind = "mac"
	KindAddress   EntityKind = "end"
	KindInterface EntityKind = "iface"
	KindSerial    EntityKind = "serial"
)

type ToolName string

const (
	ToolSummary  ToolName = "resumo_equipamentos"
	ToolEvents   ToolName = "eventos"
	ToolLog      ToolName = "log_classificado"
	ToolHealth   ToolName = "saude_recursos"
	ToolPPPoE    ToolName = "sessoes_pppoe"
	ToolPresence ToolName = "presenca_ping"
	ToolReadNow  ToolName = "ler_agora"
)

type Code string

const (
	CodeOK               Code = "OK"
	CodeBlocked          Code = "BLOCKED"
	CodeRateLimited      Code = "RATE_LIMITED"
	CodeUnauthenticated  Code = "UNAUTHENTICATED"
	CodeForbidden        Code = "FORBIDDEN"
	CodeUnavailable      Code = "UNAVAILABLE"
	CodeInvalid          Code = "INVALID_REQUEST"
	CodeVaultUnavailable Code = "VAULT_UNAVAILABLE"
)

type SessionContext struct {
	Authenticated bool
	UserName      string
	Role          access.Role
	CompanyID     string
	LocalPC       bool
}

type LiveCommandSpec struct {
	ID          string
	Command     string
	ProbeName   string
	Description string
}

type AuditRecord struct {
	ID             string
	QueryID        string
	UserName       string
	UserRole       access.Role
	CompanyID      string
	Provider       Provider
	Model          string
	Effort         string
	Tools          []string
	Targets        []string
	ScopeLabel     string
	Question       string
	QuestionMasked string
	Answer         string
	Steps          []string
	DurationMS     int64
	Status         Code
	Reason         string
	CreatedAt      time.Time
}

const (
	CodeCancelled Code = "CANCELLED"
)

type RateLimitConfig struct {
	PerDevicePerMinute  int
	PerCompanyPerMinute int
	Window              time.Duration
}

func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		PerDevicePerMinute:  6,
		PerCompanyPerMinute: 20,
		Window:              time.Minute,
	}
}

func NormalizeProvider(raw string) (Provider, bool) {
	switch raw {
	case "claude":
		return ProviderClaude, true
	case "codex":
		return ProviderCodex, true
	case "agy", "gemini":
		return ProviderAgy, true
	default:
		return "", false
	}
}
