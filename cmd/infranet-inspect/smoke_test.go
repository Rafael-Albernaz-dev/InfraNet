package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
)

func TestSmokeUsesEveryJourneyFromMarkdownAndFailsOnUIErrors(t *testing.T) {
	const document = `# Teste

| Jornada | Como conferir | Resultado | Smoke |
| --- | --- | --- | --- |
| Erros | Contar <!-- smoke:ui-count --> | | |
| Ficha | Conferir a posição do gráfico | | |
`
	run := func(n int) []smokeCase {
		t.Helper()
		cases, err := evaluateRegression(bufio.NewScanner(strings.NewReader(document)), smokeEvidence{uiErrors: n, uiEntries: 2})
		if err != nil || len(cases) != 2 || cases[1].Journey != "Ficha" || cases[1].Status != "MANUAL" {
			t.Fatalf("roteiro: %+v (%v)", cases, err)
		}
		return cases
	}
	if run(0)[0].Status != "PASS" || run(1)[0].Status != "FAIL" {
		t.Fatal("a contagem do journal não determina o resultado automático")
	}
}

func TestCollectorSmokeGradesEachEnlaceEntrySeparately(t *testing.T) {
	cases := applyCollectorCapture(nil, map[ipc.CollectorSmokeCheck]ipc.CollectorSmokeCount{
		ipc.SmokeEnlace:       {Passed: 1},
		ipc.SmokeEnlaceClient: {Failed: 1},
		ipc.SmokePingDevice:   {Passed: 1},
	})
	if cases[0].Status != "PASS" || cases[1].Status != "FALHOU" || cases[2].Status != "AGUARDANDO" || cases[3].Status != "PASS" {
		t.Fatalf("provas independentes: %+v", cases)
	}
}

func TestCollectorSmokeUsesJournalAndRecoveryOnlyWithinCapture(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Second)
	end := start.Add(8 * time.Minute)
	lost, warning, recovered := start.Add(time.Second), start.Add(3*time.Second), start.Add(4*time.Second)
	logins, preauth := 7, 0
	proof := relaySmokeEvidence{StartedAt: start, ObservedAt: end, Logins: &logins, Preauth: &preauth,
		InterruptedAt: &lost, WarningAt: &warning, RecoveredAt: &recovered}
	report := smokeReport{CaptureStartedAt: start.Format(time.RFC3339Nano),
		CaptureExpiresAt: start.Add(10 * time.Minute).Format(time.RFC3339Nano),
		Cases:            []smokeCase{{Journey: "Logins SSH do relay"}, {Journey: "Queda e retorno do relay"}}}
	path := filepath.Join(t.TempDir(), "relay.json")
	write := func() {
		t.Helper()
		body, err := json.Marshal(proof)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write()
	if err := applyRelayEvidence(&report, path); err != nil || report.Cases[0].Status != "PASS" || report.Cases[1].Status != "PASS" {
		t.Fatalf("provas da janela rejeitadas: %v %+v", err, report.Cases)
	}
	preauth++
	proof.WarningAt = nil
	proof.RecoveredAt = nil
	write()
	if err := applyRelayEvidence(&report, path); err != nil || report.Cases[0].Status != "FALHOU" || report.Cases[1].Status != "FALHOU" {
		t.Fatalf("falhas da janela mascaradas: %v %+v", err, report.Cases)
	}
	proof.ObservedAt = start.Add(11 * time.Minute)
	write()
	if err := applyRelayEvidence(&report, path); err == nil {
		t.Fatal("prova fora da janela aceita")
	}
}

func TestRelaySmokeRecoveryAcceptsQuickReadOrWarningThenReturn(t *testing.T) {
	start := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	lost := start.Add(time.Second)
	warning := lost.Add(3 * time.Second)
	quickRead := lost.Add(70 * time.Millisecond)
	lastTimelyRead := lost.Add(3 * time.Second)
	lateRead := lastTimelyRead.Add(time.Nanosecond)
	returned := lost.Add(5 * time.Second)
	cases := []struct {
		name              string
		warning, recovery *time.Time
		want              string
	}{
		{"sem aviso em 70 ms", nil, &quickRead, "PASS"},
		{"sem aviso no limite de 3 s", nil, &lastTimelyRead, "PASS"},
		{"aviso seguido de retorno espontâneo", &warning, &returned, "PASS"},
		{"sem aviso fora do prazo", nil, &lateRead, "FALHOU"},
		{"aviso sem retorno", &warning, nil, "FALHOU"},
		{"aviso depois do retorno", &warning, &quickRead, "FALHOU"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := relaySmokeEvidence{
				StartedAt: start, ObservedAt: start.Add(time.Minute), InterruptedAt: &lost,
				WarningAt: tc.warning, RecoveredAt: tc.recovery,
			}
			if got := e.recoveryCase("Queda e retorno do relay"); got.Status != tc.want {
				t.Fatalf("esperava %s, recebi %+v", tc.want, got)
			}
		})
	}
}
