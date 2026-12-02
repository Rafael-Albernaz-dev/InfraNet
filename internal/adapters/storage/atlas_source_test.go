package storage

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
)

func TestReadAtlasSourceReadsCompanyTablesConsistently(t *testing.T) {
	ctx := context.Background()
	j, target := ppStoreSetup(t)
	store := j.st
	company := companyX
	seedAtlasCompanySQL(t, store, company, target)

	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	src, code := store.ReadAtlasSource(ctx, company, now.Add(-atlassync.EventRetention))
	if code != equipment.OK {
		t.Fatalf("ReadAtlasSource failed: %s", code)
	}
	if len(src.Groups) != 2 || len(src.ConcentratorSessions) != 1 ||
		len(src.RadioLinks) != 1 || len(src.APReadings) != 1 || len(src.InterfaceAPs) != 1 || len(src.Events) != 1 {
		t.Fatalf("unexpected source counts: devices=%d groups=%d sessBatches=%d links=%d apReadings=%d ifaceAPs=%d events=%d",
			len(src.Devices), len(src.Groups), len(src.ConcentratorSessions),
			len(src.RadioLinks), len(src.APReadings), len(src.InterfaceAPs), len(src.Events))
	}
	res, err := atlassync.BuildPreview(now, src, func(s string) string { return "0123456789abcdef0123456789abcdef" }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Summary.Equipment < 2 || res.Summary.Sessions != 1 || res.Summary.Links != 1 || res.Summary.Events != 1 {
		t.Fatalf("unexpected built summary: %+v", res.Summary)
	}
}

func seedAtlasCompanySQL(t *testing.T, store *Store, company string, target equipment.PPTarget) {
	t.Helper()
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.unit == nil || store.unitID != company {
		t.Fatal("company unit not active")
	}
	credID := target.Credential.Metadata.ID
	credRev := target.Credential.Metadata.Revision
	conc := equipment.Device{
		ID: "d_conc", Name: "Conc", Address: "192.0.2.1", Port: 22, Transport: equipment.TransportSSH,
		CredentialID: credID, Revision: 1, Active: true, Role: equipment.RoleConcentrator,
	}
	ap := equipment.Device{
		ID: "d_ap", Name: "AP", Address: "192.0.2.2", Port: 22, Transport: equipment.TransportSSH,
		CredentialID: credID, Revision: 1, Active: true, Role: equipment.RoleAP,
	}
	metaBytes, err := json.Marshal(equipment.PPObservation{
		ID: "obs1", DeviceID: conc.ID, Scope: equipment.PPScope,
		Provenance: equipment.PPProvenance{
			Installation: store.installation, Company: company, DeviceID: conc.ID, Revision: conc.Revision,
			CredentialRevision: credRev, Connection: equipment.PPConnection(conc),
			Started: "2026-12-02T14:59:29Z", Ended: "2026-12-02T14:59:30Z",
		},
		Online: 1, Count: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	radioBytes, err := json.Marshal(equipment.RadioReading{
		ID: "rd1", DeviceID: ap.ID, Perspective: "AP", At: "2026-12-02T14:59:10Z",
		Revision: ap.Revision, CredentialRevision: credRev, Connection: equipment.PPConnection(ap),
		Compatible: true,
		Clients: []equipment.RadioClient{{
			MAC:     "02:00:00:00:00:01",
			Metrics: []equipment.RadioMetric{{Name: "signal", Value: -62, Unit: "dBm", At: "2026-12-02T14:59:10Z"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	execSeedSQL(t, store, credID, string(metaBytes), string(radioBytes))
}

func execSeedSQL(t *testing.T, store *Store, credID, metaJSON, radioJSON string) {
	t.Helper()
	exec := func(q string, args ...any) {
		if _, err := store.unit.Exec(q, args...); err != nil {
			t.Fatalf("seed SQL failed (%s): %v", q, err)
		}
	}
	exec(`INSERT INTO device_groups(id,parent_id,name) VALUES('g1','','Matriz'),('g2','g1','Torre')`)
	exec(`INSERT INTO devices(id,name,address,port,transport,credential_id,revision,active,`+
		`fingerprint,trust_origin,role,group_id,trashed_at) VALUES `+
		`('d_conc','Conc','192.0.2.1',22,'ssh',?,1,1,'','','concentrator','g1',''),`+
		`('d_ap','AP','192.0.2.2',22,'ssh',?,1,1,'','','ap','g2',''),`+
		`('d_trash','Lixo','192.0.2.9',22,'ssh',?,1,1,'','','ap','g2','2026-12-01T10:00:00Z')`, credID, credID, credID)
	exec(`INSERT INTO device_presence(device_id,address,last_online_at,state,since,saved_at) VALUES ` +
		`('d_conc','192.0.2.1','2026-12-02T14:59:00Z','ONLINE','2026-12-01T00:00:00Z','2026-12-02T14:59:00Z'),` +
		`('d_ap','192.0.2.2','2026-12-02T14:59:00Z','ONLINE','2026-12-01T00:00:00Z','2026-12-02T14:59:00Z')`)
	exec(`INSERT INTO pppoe_observations(id,device_id,scope,meta_json,meta_bytes,row_count,payload_bytes) `+
		`VALUES('obs1','d_conc','pppoe-active-v1',?,?,1,100)`,
		metaJSON, len(metaJSON))
	rowJSON := `{"row_id":"r1","login":"cli.um","state":"ONLINE","uptime":{"known":true,"min_ns":3600000000000}}`
	exec(`INSERT INTO pppoe_rows(observation_id,row_id,ordinal,login,address,caller_id,search_text,`+
		`uptime_ns,row_json,row_bytes) VALUES('obs1','r1',0,'cli.um','198.51.100.10',`+
		`'AA:BB:CC:DD:EE:01','cli.um',3600000000000,?,90)`, rowJSON)
	exec(`INSERT INTO pppoe_current(device_id,scope,observation_id) VALUES('d_conc','pppoe-active-v1','obs1')`)
	linkJSON := `{"concentrator_id":"d_conc","scope":"pppoe-active-v1","login":"cli.um",` +
		`"ap_id":"d_ap","mac":"02:00:00:00:00:01"}`
	exec(`INSERT INTO radio_links(concentrator_id,scope,login,body) VALUES('d_conc','pppoe-active-v1','cli.um',?)`,
		linkJSON)
	exec(`INSERT INTO radio_current(device_id,reading_id,body,payload_bytes) VALUES('d_ap','rd1',?,?)`, radioJSON, len(radioJSON))
	exec(`INSERT INTO ppp_interface_aps(concentrator_id,interface,ap_id) VALUES('d_conc','ether1','d_ap')`)
	exec(`INSERT INTO device_equipment_events(device_id,kind,name,stamp,at,row_json) VALUES
		('d_conc','reboot','Conc','2026-12-02T14:00:00Z','2026-12-02T14:00:00Z','{}'),
		('d_conc','port_change','ether1','2026-12-02T14:00:00Z','2026-12-02T14:00:00Z','{}')`)
}
