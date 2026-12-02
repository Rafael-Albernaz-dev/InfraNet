package aidiag

import (
	"strings"

	"infradesktop/internal/modules/access"
)

var closedLiveCommands = []LiveCommandSpec{
	{
		ID:          "resource",
		Command:     "/system resource print",
		ProbeName:   "resource",
		Description: "CPU, memoria e uptime do equipamento",
	},
	{
		ID:          "health",
		Command:     "/system health print",
		ProbeName:   "health",
		Description: "Temperatura, tensao e sensores de saude",
	},
	{
		ID:          "interfaces",
		Command:     "/interface print detail without-paging",
		ProbeName:   "interfaces",
		Description: "Estado e contadores das interfaces",
	},
	{
		ID:          "ppp-active",
		Command:     "/ppp active print detail without-paging",
		ProbeName:   "ppp-active",
		Description: "Sessoes PPPoE ativas no concentrador",
	},
	{
		ID:          "registration",
		Command:     "/interface wireless registration-table print stats detail without-paging",
		ProbeName:   "registration",
		Description: "Tabela de estacoes wireless registradas",
	},
	{
		ID:          "log",
		Command:     "/log print without-paging",
		ProbeName:   "log",
		Description: "Linhas recentes do log local do equipamento",
	},
}

// ClosedLiveCommands returns a copy of the explicit read-only allowlist.
func ClosedLiveCommands() []LiveCommandSpec {
	out := make([]LiveCommandSpec, len(closedLiveCommands))
	copy(out, closedLiveCommands)
	return out
}

// ResolveLiveCommand matches only an exact ID or exact canonical command in the closed allowlist.
// Any write command, unknown command, shell metacharacter, or secret/export menu is rejected.
func ResolveLiveCommand(raw string) (LiveCommandSpec, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n;|&$`<>") {
		return LiveCommandSpec{}, false
	}
	normalized := strings.Join(strings.Fields(trimmed), " ")
	for _, spec := range closedLiveCommands {
		if strings.EqualFold(normalized, spec.ID) || normalized == spec.Command {
			return spec, true
		}
	}
	return LiveCommandSpec{}, false
}

// AuthorizeSession enforces that only authenticated Admin or Technician users
// can invoke AI diagnostics, and only within their own company scope.
func AuthorizeSession(s SessionContext, targetCompany string) Code {
	if !s.Authenticated || strings.TrimSpace(s.UserName) == "" || strings.TrimSpace(s.CompanyID) == "" {
		return CodeUnauthenticated
	}
	if s.Role != access.RoleAdmin && s.Role != access.RoleTechnician {
		return CodeForbidden
	}
	if targetCompany != "" && targetCompany != s.CompanyID {
		return CodeForbidden
	}
	return CodeOK
}

// AuthorizeUnmask allows reversing pseudonyms strictly on the technician's local PC
// with an open authenticated session.
func AuthorizeUnmask(s SessionContext) Code {
	if !s.LocalPC {
		return CodeForbidden
	}
	return AuthorizeSession(s, s.CompanyID)
}
