package aidiag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

func (s *MCPServer) CallTool(ctx context.Context, name domaidiag.ToolName, rawArgs json.RawMessage) ToolResult {
	var args toolArgs
	if !decodeStrictJSON(rawArgs, &args) {
		return s.failTool(name, domaidiag.CodeInvalid, "Argumentos invalidos")
	}
	session := s.currentSession(ctx)
	if s.cfg.ExpectedCompanyID != "" && session.CompanyID != "" && session.CompanyID != s.cfg.ExpectedCompanyID {
		return s.failTool(name, domaidiag.CodeForbidden, "A empresa aberta mudou; inicie uma nova consulta")
	}
	if authCode := domaidiag.AuthorizeSession(session, args.Empresa); authCode != domaidiag.CodeOK {
		return s.failTool(name, authCode, "Sessao nao autorizada para esta consulta")
	}
	if s.cfg.Reader == nil {
		return s.failTool(name, domaidiag.CodeUnavailable, "Leitor de diagnostico indisponivel")
	}
	if !s.consumeToolBudget() {
		reason := fmt.Sprintf("limite de %d chamadas de ferramenta na consulta atingido", s.cfg.MaxToolCalls)
		s.recordAudit(ctx, session, name, nil, domaidiag.CodeRateLimited, reason)
		return s.failTool(name, domaidiag.CodeRateLimited, reason)
	}
	step := s.beginTool(name, args)
	res, targets, status, reason := s.dispatchTool(ctx, session, name, args)
	if res.IsError && status == domaidiag.CodeOK {
		status, reason = domaidiag.CodeUnavailable, "falha ao codificar resposta"
	}
	step(status)
	s.recordAudit(ctx, session, name, targets, status, reason)
	return res
}

func (s *MCPServer) currentSession(ctx context.Context) domaidiag.SessionContext {
	if s.cfg.Session == nil {
		return domaidiag.SessionContext{}
	}
	return s.cfg.Session(ctx)
}

func (s *MCPServer) dispatchTool(
	ctx context.Context, session domaidiag.SessionContext, name domaidiag.ToolName, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	switch name {
	case domaidiag.ToolSummary:
		return s.toolSummary(ctx, session.CompanyID)
	case domaidiag.ToolEvents:
		return s.toolEvents(ctx, session.CompanyID, args)
	case domaidiag.ToolLog:
		return s.toolLog(ctx, session.CompanyID, args)
	case domaidiag.ToolHealth:
		return s.toolHealth(ctx, session.CompanyID, args)
	case domaidiag.ToolPPPoE:
		return s.toolPPPoE(ctx, session.CompanyID, args)
	case domaidiag.ToolPresence:
		return s.toolPresence(ctx, session.CompanyID, args)
	case domaidiag.ToolReadNow:
		return s.toolReadNow(ctx, session.CompanyID, args)
	default:
		return errorToolResult(domaidiag.CodeInvalid, "Ferramenta indisponivel"), nil, domaidiag.CodeInvalid, "ferramenta indisponivel"
	}
}

func (s *MCPServer) companyDevices(
	ctx context.Context, companyID string,
) ([]equipment.Device, map[string]equipment.Device, domaidiag.Code) {
	devs, code := s.cfg.Reader.ListDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return nil, nil, code
	}
	byID := make(map[string]equipment.Device, len(devs))
	for _, d := range devs {
		byID[d.ID] = d
	}
	return devs, byID, domaidiag.CodeOK
}

func (s *MCPServer) resolveTargetDevice(
	ctx context.Context, companyID, requested string,
) (equipment.Device, string, domaidiag.Code) {
	// ignored: only device slice is needed for target matching.
	devs, _, code := s.companyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return equipment.Device{}, "", code
	}
	req := strings.TrimSpace(requested)
	if req == "" {
		return equipment.Device{}, "", domaidiag.CodeInvalid
	}
	if dev, ok := matchDeviceExact(devs, req); ok {
		return dev, FilterSecrets(deviceLabel(dev)), domaidiag.CodeOK
	}
	if dev, ok := matchDeviceFold(devs, req); ok {
		return dev, FilterSecrets(deviceLabel(dev)), domaidiag.CodeOK
	}
	return equipment.Device{}, "", domaidiag.CodeInvalid
}

func matchDeviceExact(devs []equipment.Device, req string) (equipment.Device, bool) {
	for _, d := range devs {
		if d.ID == req || strings.TrimSpace(d.Name) == req ||
			strings.TrimSpace(d.Address) == req || strings.TrimSpace(d.Identity) == req {
			return d, true
		}
	}
	return equipment.Device{}, false
}

func matchDeviceFold(devs []equipment.Device, req string) (equipment.Device, bool) {
	var matched equipment.Device
	count := 0
	for _, d := range devs {
		if strings.EqualFold(strings.TrimSpace(d.Name), req) ||
			strings.EqualFold(strings.TrimSpace(d.Identity), req) ||
			strings.EqualFold(strings.TrimSpace(d.Address), req) {
			matched = d
			count++
		}
	}
	return matched, count == 1
}

func (s *MCPServer) resolveOptionalDevice(
	ctx context.Context, companyID, requested string,
) (string, []string, domaidiag.Code) {
	if strings.TrimSpace(requested) == "" {
		return "", []string{}, domaidiag.CodeOK
	}
	dev, label, code := s.resolveTargetDevice(ctx, companyID, requested)
	if code != domaidiag.CodeOK {
		return "", nil, code
	}
	return dev.ID, []string{label}, domaidiag.CodeOK
}

func (s *MCPServer) toolSummary(ctx context.Context, companyID string) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: only device slice is needed for summary listing.
	devs, _, code := s.companyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	type row struct {
		Equipamento string  `json:"equipamento"`
		IP          string  `json:"ip,omitempty"`
		Papel       string  `json:"papel"`
		Estado      string  `json:"estado"`
		LatenciaMS  float64 `json:"latencia_ms,omitempty"`
		Ativo       bool    `json:"ativo"`
	}
	rows := make([]row, 0, len(devs))
	targets := make([]string, 0, len(devs))
	for _, d := range devs {
		label := FilterSecrets(deviceLabel(d))
		targets = append(targets, label)
		state, lat := "unknown", 0.0
		if d.Pulse != nil {
			state = d.Pulse.State
			if d.Pulse.LatencyMS != nil {
				lat = *d.Pulse.LatencyMS
			}
		}
		rows = append(rows, row{
			Equipamento: label, IP: FilterSecrets(strings.TrimSpace(d.Address)),
			Papel: string(d.Role), Estado: FilterSecrets(state), LatenciaMS: lat, Ativo: d.Active,
		})
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamentos":               rows,
	}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolEvents(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: slice of devices is only needed to build the lookup map.
	_, byID, code := s.companyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	deviceID, targets, code := s.resolveOptionalDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	since := resolveWindowSince(args, time.Now().UTC())
	events, code := s.cfg.Reader.ListEvents(ctx, companyID, deviceID, since, args.Tipo)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler eventos"), targets, code, "falha ao ler eventos"
	}
	type outEvent struct {
		Tipo        string               `json:"tipo"`
		Equipamento string               `json:"equipamento,omitempty"`
		Em          string               `json:"em"`
		Fim         string               `json:"fim,omitempty"`
		Estado      equipment.EventState `json:"estado,omitempty"`
		Cliente     string               `json:"cliente,omitempty"`
		Motivo      string               `json:"motivo,omitempty"`
		Contagem    uint64               `json:"contagem,omitempty"`
	}
	rows := make([]outEvent, 0, len(events))
	for _, ev := range events {
		if !withinWindowBounds(ev.At, args.InicioUnix, args.FimUnix) {
			continue
		}
		equip := ""
		if dev, ok := byID[ev.DeviceID]; ok {
			equip = FilterSecrets(deviceLabel(dev))
		}
		rows = append(rows, outEvent{
			Tipo: FilterSecrets(ev.Kind), Equipamento: equip, Em: ev.At,
			Fim: ev.EndedAt, Estado: ev.State, Cliente: FilterSecrets(ev.Login), Motivo: FilterSecrets(ev.Reason), Contagem: ev.Count,
		})
	}
	payload := map[string]any{"aviso_dados_nao_confiaveis": untrustedNotice, "eventos": rows}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolLog(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	dev, label, code := s.resolveTargetDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	since := resolveWindowSince(args, time.Now().UTC())
	rows, code := s.cfg.Reader.ListLog(ctx, companyID, dev.ID, since, args.Categoria, args.SomenteProblemas)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler log"), []string{label}, code, "falha ao ler log"
	}
	type outRow struct {
		Em        string `json:"em"`
		Categoria string `json:"categoria"`
		Nivel     string `json:"nivel"`
		Mensagem  string `json:"mensagem"`
	}
	out := make([]outRow, 0, len(rows))
	for _, r := range rows {
		if !withinWindowBounds(r.At, args.InicioUnix, args.FimUnix) {
			continue
		}
		out = append(out, outRow{
			Em:        r.At,
			Categoria: FilterSecrets(r.Category),
			Nivel:     FilterSecrets(r.Severity),
			Mensagem:  FilterSecrets(r.Message),
		})
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamento":                label,
		"linhas":                     out,
	}
	return jsonToolResult(payload, false), []string{label}, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolHealth(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	dev, label, code := s.resolveTargetDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	health, code := s.cfg.Reader.ReadHealth(ctx, companyID, dev.ID)
	if health == nil && code == domaidiag.CodeOK {
		code = domaidiag.CodeUnavailable
	}
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Saude indisponivel"), []string{label}, code, "saude indisponivel"
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamento":                label,
		"janela":                     args.Janela,
		"inicio_unix":                args.InicioUnix,
		"fim_unix":                   args.FimUnix,
		"ip":                         FilterSecrets(strings.TrimSpace(dev.Address)),
		"modelo":                     FilterSecrets(health.Model),
		"versao":                     FilterSecrets(health.Version),
		"uptime":                     FilterSecrets(health.Uptime),
		"ultimo_reinicio":            FilterSecrets(health.LastReboot),
		"cpu":                        health.CPU,
		"contagens":                  filterCountsMap(health.Counts),
	}
	return jsonToolResult(payload, false), []string{label}, domaidiag.CodeOK, ""
}

func resolveWindowSince(args toolArgs, now time.Time) time.Duration {
	if args.InicioUnix > 0 {
		diff := now.Unix() - args.InicioUnix
		if diff > 0 {
			return time.Duration(diff) * time.Second
		}
	}
	switch strings.ToLower(strings.TrimSpace(args.Janela)) {
	case "10m":
		return 10 * time.Minute
	case "1h":
		return time.Hour
	case "24h":
		return 24 * time.Hour
	case "7d":
		return 7 * 24 * time.Hour
	case "30d":
		return 30 * 24 * time.Hour
	}
	return time.Duration(max(int64(0), args.DesdeSegundos)) * time.Second
}

func withinWindowBounds(stamp string, fromUnix, toUnix int64) bool {
	if fromUnix <= 0 && toUnix <= 0 {
		return true
	}
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return true
	}
	sec := t.Unix()
	if fromUnix > 0 && sec < fromUnix {
		return false
	}
	if toUnix > 0 && sec > toUnix {
		return false
	}
	return true
}

func (s *MCPServer) toolPPPoE(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: slice of devices is only needed to build the lookup map.
	_, byID, code := s.companyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	deviceID, targets, code := s.resolveOptionalDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	sessions, code := s.cfg.Reader.ListPPPoESessions(ctx, companyID, deviceID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler sessoes PPPoE"), targets, code, "falha ao ler sessoes PPPoE"
	}
	type outSession struct {
		Equipamento string `json:"equipamento,omitempty"`
		AP          string `json:"ap,omitempty"`
		Cliente     string `json:"cliente"`
		Nome        string `json:"nome,omitempty"`
		IP          string `json:"ip,omitempty"`
		MAC         string `json:"mac,omitempty"`
		Uptime      string `json:"uptime,omitempty"`
		Estado      string `json:"estado,omitempty"`
	}
	out := make([]outSession, 0, len(sessions))
	for _, sess := range sessions {
		equip := ""
		if dev, ok := byID[sess.DeviceID]; ok {
			equip = FilterSecrets(deviceLabel(dev))
		}
		nome := ""
		if clientName := strings.TrimSpace(sess.Client); clientName != "" && clientName != sess.Login {
			nome = FilterSecrets(clientName)
		}
		out = append(out, outSession{
			Equipamento: equip,
			AP:          FilterSecrets(strings.TrimSpace(sess.AccessPoint)),
			Cliente:     FilterSecrets(strings.TrimSpace(sess.Login)),
			Nome:        nome,
			IP:          FilterSecrets(strings.TrimSpace(sess.Address)),
			MAC:         FilterSecrets(strings.TrimSpace(sess.CallerID)),
			Uptime:      FilterSecrets(strings.TrimSpace(sess.Uptime)),
			Estado:      FilterSecrets(strings.TrimSpace(sess.State)),
		})
	}
	payload := map[string]any{"aviso_dados_nao_confiaveis": untrustedNotice, "sessoes": out}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolPresence(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: slice of devices is only needed to build the lookup map.
	_, byID, code := s.companyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	filterID, targets, code := s.resolveOptionalDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	items, code := s.cfg.Reader.ListPresence(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler presenca"), targets, code, "falha ao ler presenca"
	}
	type outPresence struct {
		Equipamento string  `json:"equipamento"`
		IP          string  `json:"ip,omitempty"`
		Estado      string  `json:"estado"`
		Desde       string  `json:"desde,omitempty"`
		LatenciaMS  float64 `json:"latencia_ms,omitempty"`
		Ativo       bool    `json:"ativo"`
	}
	out := make([]outPresence, 0, len(items))
	for _, it := range items {
		if filterID != "" && it.DeviceID != filterID {
			continue
		}
		label, ip := it.DeviceID, ""
		if dev, ok := byID[it.DeviceID]; ok {
			label = FilterSecrets(deviceLabel(dev))
			ip = FilterSecrets(strings.TrimSpace(dev.Address))
		}
		out = append(out, outPresence{
			Equipamento: label, IP: ip, Estado: FilterSecrets(it.State),
			Desde: it.Since, LatenciaMS: it.LatencyMS, Ativo: it.Active,
		})
	}
	payload := map[string]any{"aviso_dados_nao_confiaveis": untrustedNotice, "presenca": out}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolReadNow(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	dev, label, code := s.resolveTargetDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	spec, ok := domaidiag.ResolveLiveCommand(args.Comando)
	if !ok {
		return errorToolResult(domaidiag.CodeBlocked, "Comando fora da lista fechada de leitura"),
			[]string{label}, domaidiag.CodeBlocked, "comando fora da lista fechada"
	}
	allowed, limitReason, limitErr := s.allowLiveRead(ctx, companyID, dev.ID)
	if limitErr != nil {
		return errorToolResult(domaidiag.CodeUnavailable, "Falha ao verificar limite de leitura"),
			[]string{label}, domaidiag.CodeUnavailable, "falha ao verificar limite"
	}
	if !allowed {
		return errorToolResult(domaidiag.CodeRateLimited, limitReason),
			[]string{label}, domaidiag.CodeRateLimited, limitReason
	}
	rawOut, runCode := s.cfg.Reader.RunLiveCommand(ctx, companyID, dev.ID, spec)
	if runCode != domaidiag.CodeOK {
		return errorToolResult(runCode, "Falha na leitura ao vivo"), []string{label}, runCode, "falha na leitura ao vivo"
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamento":                label,
		"comando_id":                 spec.ID,
		"saida":                      FilterSecrets(rawOut),
	}
	return jsonToolResult(payload, false), []string{label}, domaidiag.CodeOK, ""
}

func (s *MCPServer) allowLiveRead(ctx context.Context, companyID, deviceID string) (bool, string, error) {
	if s.cfg.Limiter != nil {
		return s.cfg.Limiter.AllowLiveRead(ctx, companyID, deviceID, s.cfg.Limits, s.cfg.Now().UTC())
	}
	allowed, reason := s.limiter.Allow(companyID, deviceID)
	return allowed, reason, nil
}

func (s *MCPServer) recordAudit(
	ctx context.Context, session domaidiag.SessionContext, tool domaidiag.ToolName,
	targets []string, status domaidiag.Code, reason string,
) {
	if s.cfg.Audit == nil {
		return
	}
	// ignored: audit recording is best-effort after building the tool response.
	_ = s.cfg.Audit.RecordQuery(ctx, domaidiag.AuditRecord{
		QueryID:   s.cfg.QueryID,
		UserName:  session.UserName,
		UserRole:  session.Role,
		CompanyID: session.CompanyID,
		Provider:  s.cfg.Provider,
		Model:     s.cfg.Model,
		Tools:     []string{string(tool)},
		Targets:   targets,
		Status:    status,
		Reason:    reason,
		CreatedAt: s.cfg.Now().UTC(),
	})
}
