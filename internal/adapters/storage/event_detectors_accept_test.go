package storage

import (
	"context"
	"fmt"
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-COLETOR-2B (Claude, 13/12/2026). Detectores de janela sobre fatos já gravados:
// docs/decisions/PROPOSTA-EVENTOS-COLETOR-2.md §4 e docs/reference/eventos/CATALOGO.md (PT06, LR08, PP04).
// RunEventDetectors avalia as regras em `now` e grava em event_records de forma idempotente.
// Vermelho até existir Store.RunEventDetectors.

func aceite2BRun(t *testing.T, j *journey, now time.Time) {
	t.Helper()
	if code := j.st.RunEventDetectors(context.Background(), companyX, now); code != equipment.OK {
		t.Fatalf("RunEventDetectors: %s", code)
	}
}

func aceite2BExec(t *testing.T, j *journey, query string, args ...any) {
	t.Helper()
	// ignored: Only the SQL error matters for the fixture.
	if _, err := j.st.unit.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func aceite2BSubject(t *testing.T, j *journey, deviceID, legacy string) string {
	t.Helper()
	var subject string
	if err := j.st.unit.QueryRow("SELECT subject FROM event_records WHERE device_id=? AND legacy_kind=?",
		deviceID, legacy).Scan(&subject); err != nil {
		t.Fatal(err)
	}
	return subject
}

// PT06: 3 quedas da mesma porta em 10 min abrem um episódio Médio; repetir não duplica;
// 15 min sem queda encerram o mesmo episódio.
func TestAceiteColetor2BPortFlappingOpensOnceAndCloses(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	dev := target.Device.ID
	now := time.Now().UTC().Truncate(time.Second)
	for _, ago := range []time.Duration{9, 6, 3} {
		aceite2BExec(t, j, `INSERT INTO device_events(device_id,kind,subject,at,before_value,after_value,source)
			VALUES(?,'PORT_DOWN','ether1',?,'','','log')`, dev, equipment.PPTime(now.Add(-ago*time.Minute)))
	}
	aceite2BRun(t, j, now)
	aceite2BRun(t, j, now)
	got := aceiteEventRecords(t, j, dev, "PORT_FLAPPING")
	if len(got) != 1 || got[0].Severity != "medium" || got[0].State != "open" || got[0].SeverityReason == "" {
		t.Fatalf("port flapping episode: %+v", got)
	}
	if s := aceite2BSubject(t, j, dev, "PORT_FLAPPING"); s != "ether1" {
		t.Fatalf("port flapping subject = %q", s)
	}
	aceite2BRun(t, j, now.Add(13*time.Minute))
	got = aceiteEventRecords(t, j, dev, "PORT_FLAPPING")
	if len(got) != 1 || got[0].State != "closed" || got[0].Ended == "" {
		t.Fatalf("port flapping after 15 min quiet: %+v", got)
	}
}

func aceite2BPingBuckets(t *testing.T, j *journey, dev string, now time.Time, n int, rttMS int) {
	t.Helper()
	for i := 0; i < n; i++ {
		bucket := bucketFloor(now.Add(-time.Duration(i*10)*time.Second), 10)
		aceite2BExec(t, j, `INSERT OR REPLACE INTO monitoring_device_buckets(device_id,resolution,bucket,
			ping_min_x10,ping_sum_x10,ping_max_x10,ping_probes,ping_replies,ping_rtt_n)
			VALUES(?,10,?,?,?,?,1,1,1)`, dev, bucket, rttMS*10, rttMS*10, rttMS*10)
	}
}

// LR08: média acima de 150 ms em 5 min, com 10 ou mais respostas, abre Latência alta Média.
// Com menos de 10 respostas, não abre.
func TestAceiteColetor2BLatencyHighNeedsTenRepliesInFiveMinutes(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	now := time.Now().UTC().Truncate(10 * time.Second)
	aceite2BPingBuckets(t, j, target.Device.ID, now, 9, 220)
	aceite2BRun(t, j, now)
	if got := aceiteEventRecords(t, j, target.Device.ID, "LATENCY_HIGH"); len(got) != 0 {
		t.Fatalf("9 replies must not open latency: %+v", got)
	}
	aceite2BPingBuckets(t, j, target.Device.ID, now, 30, 220)
	aceite2BRun(t, j, now)
	got := aceiteEventRecords(t, j, target.Device.ID, "LATENCY_HIGH")
	if len(got) != 1 || got[0].Severity != "medium" || got[0].State != "open" {
		t.Fatalf("latency episode: %+v", got)
	}
}

func aceite2BDrop(t *testing.T, j *journey, dev, login string, i int, end time.Time) {
	t.Helper()
	aceite2BExec(t, j, `INSERT INTO session_history(device_id,login,session_key,kind,connected_at,disconnected_at,reason,row_json)
		VALUES(?,?,?,'session',?,?,'peer-request','{}')`, dev, login, fmt.Sprintf("%s-%d", login, i),
		equipment.PPTime(end.Add(-5*time.Minute)), equipment.PPTime(end))
}

// PP04: 3 quedas do mesmo login em 60 min abrem "Cliente caiu várias vezes" no concentrador,
// com o login como assunto. Duas quedas não abrem.
func TestAceiteColetor2BClientFlappingIsPerLogin(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	dev := target.Device.ID
	now := time.Now().UTC().Truncate(time.Second)
	for i, ago := range []time.Duration{50, 30, 10} {
		aceite2BDrop(t, j, dev, "aceite-cliente-a", i, now.Add(-ago*time.Minute))
	}
	for i, ago := range []time.Duration{40, 20} {
		aceite2BDrop(t, j, dev, "aceite-cliente-b", i, now.Add(-ago*time.Minute))
	}
	aceite2BRun(t, j, now)
	got := aceiteEventRecords(t, j, dev, "CLIENT_FLAPPING")
	if len(got) != 1 || got[0].Severity != "medium" || got[0].State != "open" {
		t.Fatalf("client flapping: %+v", got)
	}
	if s := aceite2BSubject(t, j, dev, "CLIENT_FLAPPING"); s != "aceite-cliente-a" {
		t.Fatalf("client flapping subject = %q", s)
	}
}
