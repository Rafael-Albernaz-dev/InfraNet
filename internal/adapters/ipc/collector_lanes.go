package ipc

import (
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/equipment"
)

// CollectorRelayLanes counts the ordinary PC-to-collector relays, including
// the ordered command relay. Status uses one additional reserved relay.
const CollectorRelayLanes = 4

const collectorRelayInFlight = 4

func collectorPriority(op string) bool {
	switch op {
	case "inventory.counters", "access.bootstrap", "access.snapshot", "collector.status", "device.query-status",
		"inventory.register-status", "inventory.enroll-status", "inventory.import-status",
		"pppoe.collect-status", "pppoe.read-status", "pppoe.diagnostic-status", "radio.status":
		return true
	default:
		return false
	}
}

func collectorParallelRead(op string) bool {
	switch op {
	case "collector.health",
		"access.collector-users", "company.brand-get", "inventory.list", "inventory.get", "inventory.groups",
		"inventory.table-preference-get", "credential.list", equipment.ListPulsePoliciesOp,
		"pppoe.current", "pppoe.observation-get", "pppoe.sessions-list", "pppoe.session-get",
		"pppoe.reference-list", "pppoe.compare", "pppoe.export-page", "pppoe.diagnostic-current",
		"pppoe.diagnostic-list", "pppoe.context-counts", "pppoe.read-page", "pppoe.monitor-current",
		"pppoe.session-history", "pppoe.ppp-list", "pppoe.summary",
		"radio.ap-station-signals", "radio.current", "radio.link-current", "radio.index-current", "radio.interface-aps", "radio.enlace",
		"config.list", "config.compare", "events.list", "log.list", "log.read",
		"monitoring.series", "monitoring.interfaces", "monitoring.availability",
		"monitoring.ap-capacity", "monitoring.log-analysis":
		return true
	default:
		return false
	}
}

func capabilityScope(q Request, owner string) access.Command {
	return access.Command{
		Session: q.Session, Owner: owner, Profile: q.Profile, Activation: q.Activation,
		ExpectedProfile: q.ExpectedProfile, ExpectedActivation: q.ExpectedActivation, ReadOnly: readAuthorization(q.Op),
	}
}

func readAuthorization(op string) bool {
	switch op {
	case "inventory.table-preference-get":
		// The legacy default may be copied to the company database on first read.
		return false
	case "inventory.counters", "device.query-status", "pppoe.collect-status", "pppoe.read-status", "pppoe.diagnostic-status", "radio.status":
		return true
	default:
		return collectorParallelRead(op)
	}
}
