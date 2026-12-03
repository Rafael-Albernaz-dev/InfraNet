package main

import (
	"bufio"
	"context"
	"fmt"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func collectCollectorSmoke(ctx context.Context, client *ipc.InspectClient, since, now time.Time) (smokeReport, error) {
	source, err := openRegression()
	if err != nil {
		return smokeReport{}, err
	}
	defer source.Close()
	cases, err := evaluateRegression(bufio.NewScanner(source), smokeEvidence{})
	if err != nil {
		return smokeReport{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cases = applyCollectorSmoke(cases, measureCollectorSmoke(ctx, client, now.Sub(since)))
	report := smokeReport{Since: since.Format(time.RFC3339Nano), ObservedAt: time.Now().Format(time.RFC3339Nano),
		EvidenceSource: "collector", Cases: cases}
	if capture, code := client.CollectorSmoke(ctx); code == foundation.OK {
		report.CaptureStartedAt = capture.StartedAt.Format(time.RFC3339Nano)
		report.CaptureExpiresAt = capture.ExpiresAt.Format(time.RFC3339Nano)
		report.Cases = applyCollectorCapture(cases, capture.Checks)
	}
	return report, nil
}

func applyCollectorCapture(cases []smokeCase, checks map[ipc.CollectorSmokeCheck]ipc.CollectorSmokeCount) []smokeCase {
	for i, row := range cases {
		switch row.Journey {
		case "Abrir login e Enlace":
			cases[i] = collectorJourney("Abrir login", checks[ipc.SmokeSession], "leituras de sessão")
		case "Ping pelo concentrador e pelo AP":
			cases[i] = collectorJourney("Ping pelo concentrador", checks[ipc.SmokePingConcentrator], "janelas de ping")
		case "Tentativa de vínculo de CPE":
			cases[i] = collectorBindJourney(checks[ipc.SmokeBindStart], checks[ipc.SmokeBindResult], row.Journey)
		case "Logins SSH do relay":
			cases[i] = collectorRelayJourney(checks[ipc.SmokeRelay].Passed)
		}
	}
	return append(cases,
		collectorJourney("Abrir Enlace pela sessão", checks[ipc.SmokeEnlace], "leituras de Enlace"),
		collectorJourney("Abrir Enlace pela ficha do cliente", checks[ipc.SmokeEnlaceClient], "leituras de Enlace"),
		collectorJourney("Abrir Enlace pela ficha do AP", checks[ipc.SmokeEnlaceAP], "leituras de Enlace"),
		collectorJourney("Ping pelo topo da ficha", checks[ipc.SmokePingDevice], "janelas de ping"),
		collectorJourney("Ping pelo AP", checks[ipc.SmokePingAP], "janelas de ping"),
		smokeCase{Journey: "Queda e retorno do relay", Status: "AGUARDANDO",
			Reason: "Aguardando a observação da interface durante a interrupção controlada."})
}

func collectorJourney(name string, count ipc.CollectorSmokeCount, source string) smokeCase {
	result := smokeCase{Journey: name, Status: "AGUARDANDO", Reason: "A janela do coletor ainda não observou esta jornada."}
	if count.Passed+count.Failed == 0 {
		return result
	}
	result.Status = "PASS"
	if count.Failed > 0 {
		result.Status = "FALHOU"
	}
	result.Reason = fmt.Sprintf("%s no coletor: %d com sucesso e %d com falha.", source, count.Passed, count.Failed)
	return result
}

func collectorBindJourney(start, outcome ipc.CollectorSmokeCount, journey string) smokeCase {
	if start.Passed+start.Failed == 0 {
		return collectorJourney(journey, ipc.CollectorSmokeCount{}, "tentativas de vínculo")
	}
	if start.Passed != 1 || start.Failed > 0 || outcome.Failed > 0 {
		return smokeCase{Journey: journey, Status: "FALHOU", Reason: fmt.Sprintf(
			"Inícios com sucesso: %d. Inícios recusados: %d. Falhas de vínculo: %d.", start.Passed, start.Failed, outcome.Failed)}
	}
	return collectorJourney(journey, outcome, "resultados de vínculo")
}

func collectorRelayJourney(logins int) smokeCase {
	result := smokeCase{Journey: "Logins SSH do relay", Status: "AGUARDANDO", Reason: fmt.Sprintf(
		"O coletor recebeu %d conexões. Aguardando contagens do journal do ssh.service para a janela observada.", logins)}
	if logins > 10 {
		result.Status = "FALHOU"
	}
	return result
}

type collectorSmokeEvidence struct {
	eventsCode                foundation.Code
	events                    int
	inventoryCode             foundation.Code
	concentrators, linkedCPEs int
}

func measureCollectorSmoke(ctx context.Context, client *ipc.InspectClient, window time.Duration) collectorSmokeEvidence {
	events, eventCode := client.NetworkEvents(ctx, "", window, "")
	devices, inventoryCode := client.Devices(ctx, "", "", false)
	out := collectorSmokeEvidence{eventsCode: eventCode, events: len(events), inventoryCode: inventoryCode}
	for _, device := range devices {
		if device.Role == string(equipment.RoleConcentrator) && device.Active {
			out.concentrators++
		}
		if device.SubscriberCPE {
			out.linkedCPEs++
		}
	}
	return out
}

func applyCollectorSmoke(cases []smokeCase, evidence collectorSmokeEvidence) []smokeCase {
	for i := range cases {
		switch cases[i].Journey {
		case "Eventos abre e filtra":
			cases[i].Status, cases[i].Reason = "FALHOU", fmt.Sprintf("Consulta de eventos no coletor: %s.", evidence.eventsCode)
			if evidence.eventsCode == foundation.OK {
				cases[i].Status = "PASS"
				cases[i].Reason = fmt.Sprintf("Coletor devolveu %d eventos na janela.", evidence.events)
			}
		case "Tentativa de vínculo de CPE", "Ficha da CPE vinculada":
			cases[i].Reason = fmt.Sprintf("Inventário do coletor (%s): %d CPEs vinculadas. Observe uma tentativa de vínculo.",
				evidence.inventoryCode, evidence.linkedCPEs)
		case "AP › Clientes ao vivo a cada 2 s":
			cases[i].Reason = "Confirme a cadência da Registration na janela. O journal local não representa as leituras do coletor."
		}
	}
	return append(cases,
		smokeCase{Journey: "Abrir login e Enlace", Status: "MANUAL", Reason: fmt.Sprintf(
			"Coletor: %d concentradores ativos (%s). Meça o tempo de abertura no app.", evidence.concentrators, evidence.inventoryCode)},
		smokeCase{Journey: "Logins SSH do relay", Status: "MANUAL", Reason: "Confira os logins e preauth deste PC no ssh.service do coletor."})
}
