package storage

import "testing"

// latestCompanySchema is the newest company migration the synthetic fixtures know.
const latestCompanySchema = 38

func dropRadioFixtureSchema(t *testing.T, j *journey) {
	t.Helper()
	dropPulseFixtureSchema(t, j)
	dropInventoryBlockFixtureSchema(t, j)
	for _, table := range []string{"radio_credential_defaults", "radio_links", "radio_current", "radio_profiles", "device_radio_roles"} {
		if _, err := j.st.unit.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := j.st.unit.Exec("DELETE FROM schema_migrations WHERE version>=12"); err != nil {
		t.Fatal(err)
	}
}

func dropPPDiagnosticFixtureSchema(t *testing.T, j *journey) {
	t.Helper()
	dropRadioFixtureSchema(t, j)
	for _, table := range []string{
		"device_context_samples", "device_equipment_snapshot", "device_equipment_events", "device_monitoring_points",
		"device_session_transitions", "device_monitoring_checkpoint", "device_monitoring_limits",
		"device_monitoring_generation", "device_monitoring_packages", "device_monitoring_package_status",
	} {
		if _, err := j.st.unit.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	v7 := "DROP TABLE equipment_read_receipt_migration; ALTER TABLE devices DROP COLUMN role; " +
		"DROP INDEX pppoe_rows_service_vlan; DELETE FROM schema_migrations WHERE version>=7"
	if _, e := j.st.unit.Exec(v7); e != nil {
		t.Fatal(e)
	}
	for _, table := range []string{
		"pppoe_diagnostic_attempts", "pppoe_diagnostic_current", "pppoe_diagnostic_rows", "pppoe_diagnostic_observations",
	} {
		if _, err := j.st.unit.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := j.st.unit.Exec("DELETE FROM schema_migrations WHERE version=6"); err != nil {
		t.Fatal(err)
	}
}
func dropPulseFixtureSchema(t *testing.T, j *journey) {
	t.Helper()
	var latest int
	if e := j.st.unit.QueryRow("SELECT max(version) FROM schema_migrations").Scan(&latest); e != nil || latest > latestCompanySchema {
		t.Fatal("company migration newer than the fixture rewind; extend the rewind chain", latest, e)
	}
	// ignored: Only the SQL error is consumed; the result carries no required domain value.
	if _, err := j.st.unit.Exec("DROP VIEW IF EXISTS events; DROP VIEW IF EXISTS pppoe_row_values"); err != nil {
		t.Fatal(err)
	}
	if latest >= 38 {
		// ignored: Only the SQL error is consumed.
		if _, err := j.st.unit.Exec("DROP TABLE pulse_policies"); err != nil {
			t.Fatal(err)
		}
	}
	if latest >= 37 {
		dropEventRecordsFixtureSchema(t, j)
	}
	if latest >= 30 {
		for _, col := range []string{"note", "maintenance_until", "maintenance_reason", "trashed_at", "purged_at"} {
			// ignored: Only the SQL error is consumed.
			if _, err := j.st.unit.Exec("ALTER TABLE devices DROP COLUMN " + col); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, table := range []string{"monitoring_series_limits", "monitoring_ap_clients",
		"monitoring_interface_buckets", "monitoring_interfaces", "monitoring_device_buckets",
		"atlas_outbox_live_reads", "atlas_outbox_session_changes", "atlas_outbox_events",
		"atlas_outbox_snapshots", "atlas_link",
		"collector_read_attempt_hourly", "collector_read_fault_hourly", "collector_sample_buckets",
		"collector_read_state", "collector_read_attempts",
		"collector_connectivity_events", "collector_samples", "enlace_mac_refusals", "enlace_mac_attempts",
		"ap_map_divergences", "ap_map_revision",
		"device_log_lines", "device_log_mark",
		"cpe_link_blocks",
		"cpe_auth_refusals",
		"ppp_log_reasons", "device_events", "ap_client_samples",
		"config_versions", "config_backup_status", "cpe_logins", "ppp_interface_aps",
		"ppp_secret_removals", "ppp_catalog", "device_presence",
		"device_pulse_events", "network_events",
		"device_boot_checkpoint",
		"device_identity_checkpoint",
		"session_history",
		"session_collection_checkpoint", "session_history_generation"} {
		// ignored: Only the SQL error is consumed; the result carries no required domain value.
		if _, err := j.st.unit.Exec("DROP TABLE IF EXISTS " + table); err != nil {
			t.Fatal(err)
		}
	}
	// ignored: Only the SQL error is consumed; the result carries no required domain value.
	if _, err := j.st.unit.Exec("DELETE FROM schema_migrations WHERE version>=17"); err != nil {
		t.Fatal(err)
	}
}
