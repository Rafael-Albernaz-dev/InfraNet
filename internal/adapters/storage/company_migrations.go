package storage

import (
	"database/sql"
	"fmt"
)

// Company migrations, in version order. Their bytes are checksummed into
// schema_migrations, so the files never change once released.
var (
	companySchema                    = companyMigration("001_schema.sql")
	companyBrandSchema               = companyMigration("002_brand.sql")
	companyEquipmentSchema           = companyMigration("003_equipment.sql")
	companyOperationalSchema         = companyMigration("004_operational.sql")
	companyPPPoESchema               = companyMigration("005_pppoe.sql")
	companyPPDiagnosticSchema        = companyMigration("006_pppoe_diagnostics.sql")
	companySessionsOfflineSchema     = companyMigration("007_sessions_offline.sql")
	companySessionContextSchema      = companyMigration("008_session_context.sql")
	companyDeviceMonitoringSchema    = companyMigration("009_device_monitoring.sql")
	companyEquipmentInsightsSchema   = companyMigration("010_equipment_insights.sql")
	companyContextPeaksSchema        = companyMigration("011_context_peaks.sql")
	companyRadioSchema               = companyMigration("012_radio.sql")
	companyRadioJourneySchema        = companyMigration("013_radio_journey.sql")
	companyInventoryBlockSchema      = companyMigration("014_inventory_block.sql")
	companyTablePreferencesSchema    = companyMigration("015_table_preferences.sql")
	companyPPPCatalogSchema          = companyMigration("018_ppp_catalog.sql")
	companyPulseHistorySchema        = companyMigration("017_pulse_history.sql")
	companyGroupsIdentitySchema      = companyMigration("016_groups_identity.sql")
	companyEnlaceSchema              = companyMigration("019_enlace.sql")
	companyConfigSchema              = companyMigration("020_config_versions.sql")
	companyNetworkEventsSchema       = companyMigration("021_network_events.sql")
	companyNetworkCleanupSchema      = companyMigration("022_network_events_cleanup.sql")
	companyNetworkReasonSchema       = companyMigration("023_network_event_reason.sql")
	companyPPPSecretRemovalsSchema   = companyMigration("024_ppp_secret_removals.sql")
	companyEventsLogSchema           = companyMigration("025_events_log.sql")
	companyDeviceLogSchema           = companyMigration("026_device_log.sql")
	companyLinkBlockSchema           = companyMigration("027_link_blocks.sql")
	companyAPMapRevisionSchema       = companyMigration("028_ap_map_revision.sql")
	companyEnlaceMACAttemptsSchema   = companyMigration("029_enlace_mac_attempts.sql")
	companyWorkspaceDeviceSchema     = companyMigration("030_workspace_device_fields.sql")
	companyCollectorSamplesSchema    = companyMigration("031_collector_samples.sql")
	companyConnectivityEventsSchema  = companyMigration("032_collector_connectivity_events.sql")
	companyCollectorReadHealthSchema = companyMigration("033_collector_read_health.sql")
	companyAtlasSyncSchema           = companyMigration("034_atlas_sync.sql")
	companyMonitoringSeriesSchema    = companyMigration("035_monitoring_series.sql")
	companyMonitoringPingRTTSchema   = companyMigration("036_monitoring_ping_rtt.sql")
	companyEventRecordsSchema        = companyMigration("037_event_records.sql")
	companyPulsePolicySchema         = companyMigration("038_pulse_policy.sql")
)

// companyMigration reads one company migration from the single migrations embed.
func companyMigration(name string) string {
	b, err := migrations.ReadFile("migrations/company/" + name)
	if err != nil {
		panic(fmt.Sprintf("company migration %s missing from embed: %v", name, err))
	}
	return string(b)
}

func companySchemas() []string {
	return []string{companySchema, companyBrandSchema, companyEquipmentSchema, companyOperationalSchema,
		companyPPPoESchema, companyPPDiagnosticSchema, companySessionsOfflineSchema, companySessionContextSchema,
		companyDeviceMonitoringSchema, companyEquipmentInsightsSchema, companyContextPeaksSchema,
		companyRadioSchema,
		companyRadioJourneySchema,
		companyInventoryBlockSchema,
		companyTablePreferencesSchema,
		companyGroupsIdentitySchema,
		companyPulseHistorySchema, companyPPPCatalogSchema, companyEnlaceSchema, companyConfigSchema,
		companyNetworkEventsSchema, companyNetworkCleanupSchema, companyNetworkReasonSchema,
		companyPPPSecretRemovalsSchema, companyEventsLogSchema, companyDeviceLogSchema, companyLinkBlockSchema, companyAPMapRevisionSchema,
		companyEnlaceMACAttemptsSchema, companyWorkspaceDeviceSchema, companyCollectorSamplesSchema, companyConnectivityEventsSchema,
		companyCollectorReadHealthSchema, companyAtlasSyncSchema, companyMonitoringSeriesSchema, companyMonitoringPingRTTSchema,
		companyEventRecordsSchema, companyPulsePolicySchema}
}
func applyCompanyMigrations(db *sql.DB, current int, schemas []string) error {
	for version := current + 1; version <= len(schemas); version++ {
		if err := applyCompanyMigration(db, version, schemas[version-1]); err != nil {
			return err
		}
	}
	return nil
}

func applyCompanyMigration(db *sql.DB, version int, source string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(source); err == nil && version == 7 {
		err = migrateReadReceipts(tx)
	}
	if err == nil && version == 16 {
		err = migrateLegacyGroups(tx)
	}
	if err == nil {
		_, err = tx.Exec("INSERT INTO schema_migrations VALUES(?,?)", version, checksum([]byte(source)))
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
