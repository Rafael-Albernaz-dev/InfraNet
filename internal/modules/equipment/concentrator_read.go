package equipment

const (
	ConcSummary      = "conc-summary"
	ConcRadius       = "conc-radius"
	ConcRadiusConfig = "conc-radius-config"
	ConcRadiusLive   = "conc-radius-live"
	ConcAddresses    = "conc-addresses"
	ConcPools        = "conc-pools"
	ConcRoutes       = "conc-routes"
	ConcDNS          = "conc-dns"
	ConcServices     = "conc-services"
	ConcResources    = "conc-resources"
	ConcHealth       = "conc-health"
	ConcBoard        = "conc-board"
	ConcClock        = "conc-clock"
	ConcUsers        = "conc-users"
	ConcUsersLive    = "conc-users-live"
)

func IsConcentratorRead(scope string) bool {
	switch scope {
	case ConcSummary, ConcRadius, ConcRadiusConfig, ConcRadiusLive, ConcAddresses, ConcPools, ConcRoutes, ConcDNS, ConcServices,
		ConcResources, ConcHealth, ConcBoard, ConcClock, ConcUsers, ConcUsersLive:
		return true
	default:
		return false
	}
}

// ConcentratorData carries the selected fields of a row, never a command transcript.
type ConcentratorData struct {
	Fields map[string]string `json:"fields"`
}
