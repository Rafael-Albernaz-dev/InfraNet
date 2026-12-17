package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/devicelog"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/monitoring"
	"infradesktop/internal/modules/pulse"
	"infradesktop/internal/modules/terminal"
)

func dbStatsEventKind(kind string) string {
	switch kind {
	case pulse.EventNoNetwork, pulse.EventNoEdgeAccess, pulse.EventBurst, pulse.EventEdgeNoResponse,
		pulse.EventGatewayNoResponse, pulse.EventReadFailing,
		equipment.EventCPETransferred, equipment.EventCPEIPChanged, equipment.EventCPELinkCorrected, equipment.EventCPEKeyAccepted,
		equipment.EventCPEAuthRefused, equipment.EventCPELinkedByMAC,
		devicelog.EventPPPSession, devicelog.EventPort, devicelog.EventVPNDown,
		devicelog.EventLoginFailure, devicelog.EventDeviceAccess, devicelog.EventConfigChange,
		devicelog.EventRADIUSFallback, devicelog.EventScriptError, devicelog.EventPortCollision,
		devicelog.EventRadioClientDrop, devicelog.EventPowerReboot,
		"OFFLINE", "ONLINE", "FIRMWARE", "IDENTITY", "MODEL", "REPLACED", "REBOOT", "PORT_CHANGE",
		"COLLECTION_GAP", "WALLET_REMOVED", "AP_CHANGED", "AP_CLIENTS_LOST", "LOG_GAP",
		"HEALTH_SPIKE", "STORAGE_LIMIT", "LIVE_READ_REQUEST", "PORT_DOWN", "PORT_UP", "PORT_SPEED", terminal.Event:
		return kind
	default:
		return "OTHER"
	}
}

func readDBEventSizes(ctx context.Context, tx *sql.Tx, out map[string]EventSize, now time.Time) error {
	const stmt = `SELECT kind, count(*), count(CASE WHEN unixepoch(started_at) BETWEEN ? AND ? THEN 1 END)
		FROM events GROUP BY kind`
	rows, err := tx.QueryContext(ctx, stmt, now.Add(-7*24*time.Hour).Unix(), now.Unix())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var total, recent int64
		if err = rows.Scan(&kind, &total, &recent); err != nil {
			return err
		}
		kind = dbStatsEventKind(kind)
		prev := out[kind]
		out[kind] = EventSize{Total: prev.Total + total, Last7Days: prev.Last7Days + recent}
	}
	return rows.Err()
}

func readDBSeriesSizes(ctx context.Context, tx *sql.Tx, out map[string]int64) error {
	const device = `SELECT count(CASE WHEN sessions_n>0 AND d.role<>? THEN 1 END),
		count(CASE WHEN sessions_n>0 AND d.role=? THEN 1 END),
		count(CASE WHEN cpu_n>0 THEN 1 END), count(CASE WHEN mem_n>0 THEN 1 END),
		count(CASE WHEN temp_n>0 THEN 1 END), count(CASE WHEN volt_n>0 THEN 1 END),
		count(CASE WHEN ping_rtt_n>0 THEN 1 END), count(CASE WHEN sig_n>0 OR noise_n>0 THEN 1 END),
		count(CASE WHEN ap_tp_n>0 OR ap_cap_n>0 THEN 1 END)
		FROM monitoring_device_buckets b JOIN devices d ON d.id=b.device_id`
	kinds := []string{monitoring.KindSessions, monitoring.KindAPClients, monitoring.KindCPU, monitoring.KindMem,
		monitoring.KindTemp, monitoring.KindVolt, monitoring.KindLatency, monitoring.KindAPSignal, monitoring.KindAPCapacity}
	counts := make([]int64, len(kinds))
	dest := make([]any, len(kinds))
	for i := range counts {
		dest[i] = &counts[i]
	}
	if err := tx.QueryRowContext(ctx, device, equipment.RoleAP, equipment.RoleAP).Scan(dest...); err != nil {
		return err
	}
	for i, kind := range kinds {
		out[kind] = counts[i]
	}
	const iface = `SELECT count(*), count(CASE WHEN lower(m.kind)=? OR lower(m.name) LIKE ? THEN 1 END)
		FROM monitoring_interface_buckets b JOIN monitoring_interfaces m ON m.id=b.iface_id
		WHERE b.samples>0`
	var interfaces, apTraffic int64
	wireless := monitoring.RouterOSWirelessInterfaceKind
	if err := tx.QueryRowContext(ctx, iface, wireless, wireless+"%").Scan(&interfaces, &apTraffic); err != nil {
		return err
	}
	out[monitoring.KindTraffic], out[monitoring.KindInterface], out[monitoring.KindAPTraffic] = interfaces, interfaces, apTraffic
	return nil
}
