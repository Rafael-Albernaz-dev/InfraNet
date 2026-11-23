package main

import (
	"bufio"
	"strings"
	"testing"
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
