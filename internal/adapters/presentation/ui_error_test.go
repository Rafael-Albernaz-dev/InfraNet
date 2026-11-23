package presentation

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

func TestReportUIErrorRedactsAndDeduplicatesStderr(t *testing.T) {
	var app App
	out, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stderr
	os.Stderr = out
	t.Cleanup(func() { os.Stderr = original })
	stack := "TypeError: detalhe\nfn@http://[2001:db8::1]:34115/app.js:10\n" +
		"at f2\nat f3\nat f4\nat f5\nat f6"
	for range 2 {
		app.ReportUIError("pppoe", "Sessões", "TypeError", "falhou 192.0.2.1 02:00:00:00:00:01\n"+strings.Repeat("x", 220), stack)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(got, []byte("\n")) != 1 || !bytes.HasPrefix(got, []byte("ui error screen=pppoe block=Sessões name=TypeError")) {
		t.Fatalf("unexpected log: %s", got)
	}
	for _, forbidden := range []string{"192.0.2.1", "2001:db8::1", "02:00:00:00:00:01", "f6", strings.Repeat("x", 200)} {
		if bytes.Contains(got, []byte(forbidden)) {
			t.Fatalf("unexpected content %q in %s", forbidden, got)
		}
	}
	if !bytes.Contains(got, []byte("at f5")) {
		t.Fatalf("fifth frame missing: %s", got)
	}
}

func TestUIErrorLogAllowsRepeatAfterTenSeconds(t *testing.T) {
	var log uiErrorLog
	var out bytes.Buffer
	now := time.Now()
	log.write(&out, now, "first error")
	log.write(&out, now.Add(9*time.Second), "first error")
	log.write(&out, now.Add(10*time.Second), "first error")
	if got := out.String(); got != "first error\nfirst error\n" {
		t.Fatalf("unexpected log: %q", got)
	}
}
