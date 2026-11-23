package storage

import (
	"testing"
	"time"

	"infradesktop/internal/modules/pppoe"
)

func flapSession(t *testing.T, j *journey) (string, string, string) {
	t.Helper()
	var connected, ended, reason string
	err := j.st.unit.QueryRow("SELECT connected_at,disconnected_at,reason FROM session_history WHERE login='ana' "+
		"AND kind='session' ORDER BY id DESC LIMIT 1").Scan(&connected, &ended, &reason)
	if err != nil {
		t.Fatal(err)
	}
	return connected, ended, reason
}

// A client drops, reconnects and drops again within 3 min, before the second line
// is read: the first line already closed the first session and stays with it, also
// when the 300 lines are read again after a service restart.
func TestLogLineClosesOnlyOneSessionOfFlappingClient(t *testing.T) {
	t.Parallel()
	j, target := ppStoreSetup(t)
	ppSynthetic(t, j, target, 1, "ana")
	ppSynthetic(t, j, target, 1, "outro")
	first := aceiteLogDrop("ana", time.Now().UTC().Add(-10*time.Second).Truncate(time.Second))
	aceiteLogSave(t, j, target, first)
	if _, _, reason := flapSession(t, j); reason != "A CPE parou de responder" {
		t.Fatalf("primeira queda sem motivo: %q", reason)
	}
	ppSynthetic(t, j, target, 1, "ana")
	ppSynthetic(t, j, target, 1, "outro")
	connected, ended, reason := flapSession(t, j)
	if ended < connected || reason != pppoe.UnknownDisconnectReason {
		t.Fatalf("segunda queda herdou a linha da primeira: %s → %s %q", connected, ended, reason)
	}
	aceiteLogSave(t, j, target, first)
	if _, again, reason := flapSession(t, j); reason != pppoe.UnknownDisconnectReason || again != ended {
		t.Fatalf("releitura da primeira linha mexeu na segunda sessão: %s %q", again, reason)
	}
	second := aceiteLogDrop("ana", time.Now().UTC().Truncate(time.Second))
	aceiteLogSave(t, j, target, second)
	if _, _, reason := flapSession(t, j); reason != "A CPE parou de responder" {
		t.Fatalf("linha da segunda queda não aplicou: %q", reason)
	}
}
