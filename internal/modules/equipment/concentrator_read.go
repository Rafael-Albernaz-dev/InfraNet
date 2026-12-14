package equipment

import (
	"strings"
	"unicode/utf8"
)

const (
	APAccessList        = "ap-access-list"
	ConcSummary         = "conc-summary"
	ConcRadius          = "conc-radius"
	ConcRadiusConfig    = "conc-radius-config"
	ConcRadiusLive      = "conc-radius-live"
	ConcAddresses       = "conc-addresses"
	ConcPools           = "conc-pools"
	ConcRoutes          = "conc-routes"
	ConcDNS             = "conc-dns"
	ConcServices        = "conc-services"
	ConcResources       = "conc-resources"
	ConcCores           = "conc-cores"
	ConcHealth          = "conc-health"
	ConcBoard           = "conc-board"
	ConcClock           = "conc-clock"
	ConcUsers           = "conc-users"
	ConcUsersLive       = "conc-users-live"
	ConcFirewallFilter  = "conc-firewall-filter"
	ConcFirewallNAT     = "conc-firewall-nat"
	ConcFirewallMangle  = "conc-firewall-mangle"
	ConcAddressLists    = "conc-address-lists"
	ConcAddressListPage = "conc-address-list-page"
	ConcDHCP            = "conc-dhcp"
	ConcBridge          = "conc-bridge"
	ConcSwitch          = "conc-switch"
	ConcHardware        = "conc-hardware"
	ConcCPUProfile      = "conc-cpu-profile"
	ConcLicense         = "conc-license"
	ConcHistory         = "conc-history"
	ConcPhysical        = "conc-physical"
)

func IsConcentratorRead(scope string) bool {
	switch scope {
	case APAccessList, ConcSummary, ConcRadius, ConcRadiusConfig, ConcRadiusLive, ConcAddresses, ConcPools, ConcRoutes, ConcDNS, ConcServices,
		ConcResources, ConcCores, ConcHealth, ConcBoard, ConcClock, ConcUsers, ConcUsersLive, ConcFirewallFilter, ConcFirewallNAT,
		ConcFirewallMangle, ConcAddressLists, ConcAddressListPage, ConcDHCP, ConcBridge, ConcSwitch, ConcHardware, ConcCPUProfile, ConcLicense,
		ConcHistory, ConcPhysical:
		return true
	default:
		return false
	}
}

// AllowsAPSystemRead admits the scopes shared by the AP's IP and System tabs.
func AllowsAPSystemRead(scope string) bool {
	switch scope {
	case ConcAddresses, ConcRoutes, ConcDNS, ConcServices, ConcResources, ConcCores, ConcHealth, ConcBoard, ConcClock,
		ConcUsers, ConcUsersLive, ConcHistory, ConcHardware, ConcCPUProfile:
		return true
	default:
		return false
	}
}

// ConcentratorData carries the selected fields of a row, never a command transcript.
type ConcentratorData struct {
	Fields map[string]string `json:"fields"`
}

const ConcAddressPageSize = 25

type ConcAddressQuery struct {
	List   string `json:"list"`
	Search string `json:"search"`
	Page   int    `json:"page"`
}

func ValidConcAddressQuery(scope string, q *ConcAddressQuery) bool {
	if scope != ConcAddressListPage {
		return q == nil
	}
	return q != nil && strings.TrimSpace(q.List) != "" &&
		len(q.List) <= 256 && len(q.Search) <= 256 && utf8.ValidString(q.List) && utf8.ValidString(q.Search) &&
		q.Page >= 0 && q.Page <= 100000
}

func SameConcAddressQuery(a, b *ConcAddressQuery) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
