package main

import (
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/routerssh"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func toolBudget(name string) time.Duration {
	switch name {
	case "status", "db_stats":
		return 15 * time.Second
	case "probe", "exec":
		return 40 * time.Second
	default:
		return 25 * time.Second
	}
}

func statusFailure(code foundation.Code) toolResult {
	if code == foundation.Unavailable {
		return resultText("O daemon local está parado ou inacessível. Confira se o InfraNet está em execução.", true)
	}
	return resultCode(code)
}

func resultCode(code foundation.Code) toolResult {
	return resultText(toolErrorMessage(code), true)
}

func toolErrorMessage(code foundation.Code) string {
	switch code {
	case foundation.Unauthenticated:
		return loginMessage
	case ipc.CollectorUnavailable:
		return "O relay não alcançou o coletor. Confira se a VPN está ligada e se o coletor está em execução."
	case foundation.Deadline:
		return "A leitura excedeu o tempo limite de resposta."
	case foundation.Invalid:
		return "Solicitação inválida. Confira os parâmetros e se o alvo existe no inventário."
	case foundation.Denied:
		return "A sessão atual não tem permissão para esta leitura."
	case foundation.ProfileChanged:
		return "A empresa ou a sessão ativa mudou durante a leitura. Confira a empresa selecionada no app."
	case foundation.Unavailable:
		return "A leitura está indisponível no daemon. Confira a versão e o estado do serviço."
	case foundation.Version:
		return "As versões do inspetor e do daemon são incompatíveis."
	case foundation.Busy:
		return "O serviço está ocupado com outra operação. Tente novamente depois que ela terminar."
	default:
		return "O serviço não conseguiu concluir a leitura."
	}
}

func deviceReadResult(report ipc.InspectProbeReport, code foundation.Code) toolResult {
	if report.ProbeResult == nil {
		return reply(report, code)
	}
	if report.Code == equipment.OK {
		return resultJSON(report, false)
	}
	msg := deviceReadErrorMessage(report.Code, report.Reason)
	result := resultText(msg, true)
	// Keep the timings and any already sanitized partial output for diagnosis.
	details := resultJSON(report, true)
	result.Content = append(result.Content, details.Content...)
	return result
}

func deviceReadErrorMessage(code equipment.Code, reason string) string {
	if code == equipment.RadioCodeDeadlineExceeded && reason == routerssh.InspectReasonConnect {
		return "O prazo acabou na abertura da conexão SSH. Confira o acesso ao equipamento pela VPN."
	}
	switch code {
	case equipment.RadioCodeDeadlineExceeded, equipment.RadioCodeConnectFailed, equipment.RadioCodeSSHConnectionLost:
		return "O equipamento não respondeu a tempo ou encerrou a conexão. Confira se está acessível pela VPN."
	case ipc.InspectCommandBlocked:
		return "O comando está fora da lista de leituras permitidas para este equipamento."
	case equipment.RadioCodeRemoteAuthFailed, equipment.RadioCodeRemotePermissionDenied:
		return "O equipamento recusou a autenticação ou a permissão de leitura."
	case equipment.TrustRequired, equipment.TrustChanged:
		return "A chave SSH precisa ser conferida no aplicativo antes da leitura."
	case equipment.Invalid:
		return "O equipamento ou seu transporte cadastrado não admite esta leitura."
	case equipment.Partial:
		return "O equipamento retornou somente parte da leitura."
	default:
		return toolErrorMessage(foundation.Code(code))
	}
}
