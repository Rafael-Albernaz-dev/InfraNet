package aidiag

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

type toolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema toolSchema      `json:"inputSchema"`
	Annotations map[string]bool `json:"annotations"`
}

type toolSchema struct {
	Type       string                       `json:"type"`
	Properties map[string]map[string]string `json:"properties"`
	Required   []string                     `json:"required,omitempty"`
	Additional bool                         `json:"additionalProperties"`
}

type toolArgs struct {
	Empresa          string `json:"empresa,omitempty"`
	Equipamento      string `json:"equipamento,omitempty"`
	Comando          string `json:"comando,omitempty"`
	DesdeSegundos    int64  `json:"desde_segundos,omitempty"`
	Tipo             string `json:"tipo,omitempty"`
	Categoria        string `json:"categoria,omitempty"`
	SomenteProblemas bool   `json:"somente_problemas,omitempty"`
}

func productTools() []toolDef {
	return []toolDef{
		makeToolDef(domaidiag.ToolSummary, "Resumo pseudonimizado dos equipamentos da empresa"),
		makeToolDef(domaidiag.ToolEvents, "Eventos da rede e quedas PPP pseudonimizados",
			"equipamento?", "desde_segundos?", "tipo?"),
		makeToolDef(domaidiag.ToolLog, "Log local classificado do equipamento, pseudonimizado",
			"equipamento", "desde_segundos?", "categoria?", "somente_problemas?"),
		makeToolDef(domaidiag.ToolHealth, "Saude e recursos do equipamento, pseudonimizados",
			"equipamento"),
		makeToolDef(domaidiag.ToolPPPoE, "Sessoes PPPoE gravadas, pseudonimizadas",
			"equipamento?"),
		makeToolDef(domaidiag.ToolPresence, "Presenca e ping gravados dos equipamentos",
			"equipamento?"),
		makeToolDef(domaidiag.ToolReadNow, "Leitura ao vivo somente em lista fechada com limite por minuto",
			"equipamento", "comando"),
	}
}

func makeToolDef(name domaidiag.ToolName, desc string, fields ...string) toolDef {
	s := toolSchema{Type: "object", Properties: map[string]map[string]string{}}
	for _, field := range fields {
		key := field
		if strings.HasSuffix(field, "?") {
			key = strings.TrimSuffix(field, "?")
		} else {
			s.Required = append(s.Required, key)
		}
		typ := "string"
		switch key {
		case "desde_segundos":
			typ = "integer"
		case "somente_problemas":
			typ = "boolean"
		}
		s.Properties[key] = map[string]string{"type": typ}
	}
	return toolDef{
		Name:        string(name),
		Description: desc,
		InputSchema: s,
		Annotations: map[string]bool{
			"readOnlyHint":    true,
			"destructiveHint": false,
			"idempotentHint":  true,
			"openWorldHint":   name == domaidiag.ToolReadNow,
		},
	}
}

func (s *MCPServer) CallTool(ctx context.Context, name domaidiag.ToolName, rawArgs json.RawMessage) ToolResult {
	var args toolArgs
	if !decodeStrictJSON(rawArgs, &args) {
		return errorToolResult(domaidiag.CodeInvalid, "Argumentos invalidos")
	}
	session := s.currentSession(ctx)
	if s.cfg.ExpectedCompanyID != "" && session.CompanyID != "" && session.CompanyID != s.cfg.ExpectedCompanyID {
		return errorToolResult(domaidiag.CodeForbidden, "A empresa aberta mudou; inicie uma nova consulta")
	}
	if authCode := domaidiag.AuthorizeSession(session, args.Empresa); authCode != domaidiag.CodeOK {
		return errorToolResult(authCode, "Sessao nao autorizada para esta consulta")
	}
	if s.cfg.Reader == nil || s.pseudo == nil {
		return errorToolResult(domaidiag.CodeUnavailable, "Leitor de diagnostico indisponivel")
	}
	step := s.beginTool(name, args)
	res, targets, status, reason := s.dispatchTool(ctx, session, name, args)
	step()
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

func (s *MCPServer) resolveCompanyDevices(
	ctx context.Context, companyID string,
) ([]equipment.Device, map[string]string, map[string]equipment.Device, domaidiag.Code) {
	devs, code := s.cfg.Reader.ListDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return nil, nil, nil, code
	}
	idToAlias, err := s.pseudo.deviceAliases(ctx, companyID, devs)
	if err != nil {
		return nil, nil, nil, domaidiag.CodeVaultUnavailable
	}
	aliasToDev := make(map[string]equipment.Device, len(devs))
	for _, d := range devs {
		aliasToDev[idToAlias[d.ID]] = d
	}
	return devs, idToAlias, aliasToDev, domaidiag.CodeOK
}

func (s *MCPServer) resolveTargetDevice(
	ctx context.Context, companyID, requested string,
) (equipment.Device, string, domaidiag.Code) {
	// ignored: only the alias-to-device lookup map is needed here.
	_, _, aliasToDev, code := s.resolveCompanyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return equipment.Device{}, "", code
	}
	req := strings.TrimSpace(requested)
	if dev, ok := aliasToDev[req]; ok {
		return dev, req, domaidiag.CodeOK
	}
	return equipment.Device{}, "", domaidiag.CodeInvalid
}

func (s *MCPServer) toolSummary(ctx context.Context, companyID string) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: reverse alias lookup map is not needed for summary listing.
	devs, idToAlias, _, code := s.resolveCompanyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	type row struct {
		Equipamento string  `json:"equipamento"`
		Papel       string  `json:"papel"`
		Estado      string  `json:"estado"`
		LatenciaMS  float64 `json:"latencia_ms,omitempty"`
		Ativo       bool    `json:"ativo"`
	}
	rows := make([]row, 0, len(devs))
	targets := make([]string, 0, len(devs))
	for _, d := range devs {
		alias := idToAlias[d.ID]
		targets = append(targets, alias)
		state, lat := "unknown", 0.0
		if d.Pulse != nil {
			state = d.Pulse.State
			if d.Pulse.LatencyMS != nil {
				lat = *d.Pulse.LatencyMS
			}
		}
		rows = append(rows, row{
			Equipamento: alias, Papel: string(d.Role), Estado: state, LatenciaMS: lat, Ativo: d.Active,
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
	// ignored: only the alias maps are needed to resolve the event scope.
	_, idToAlias, aliasToDev, code := s.resolveCompanyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	deviceID, targets := "", []string{}
	if strings.TrimSpace(args.Equipamento) != "" {
		dev, ok := aliasToDev[strings.TrimSpace(args.Equipamento)]
		if !ok {
			return errorToolResult(domaidiag.CodeInvalid, "Equipamento nao encontrado"), nil, domaidiag.CodeInvalid, "equipamento nao encontrado"
		}
		deviceID = dev.ID
		targets = append(targets, strings.TrimSpace(args.Equipamento))
	}
	since := time.Duration(max(int64(0), args.DesdeSegundos)) * time.Second
	events, code := s.cfg.Reader.ListEvents(ctx, companyID, deviceID, since, args.Tipo)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler eventos"), targets, code, "falha ao ler eventos"
	}
	snapshot, err := s.cfg.Preparation.get(ctx, s.cfg.Reader, companyID, s.cfg.Now)
	if err != nil {
		return vocabularyError()
	}
	known := snapshot.terms
	type outEvent struct {
		Tipo        string `json:"tipo"`
		Equipamento string `json:"equipamento,omitempty"`
		Em          string `json:"em"`
		Fim         string `json:"fim,omitempty"`
		Cliente     string `json:"cliente,omitempty"`
		Motivo      string `json:"motivo,omitempty"`
		Contagem    uint64 `json:"contagem,omitempty"`
	}
	rows := make([]outEvent, 0, len(events))
	for _, ev := range events {
		loginAlias, err := s.pseudo.Pseudonymize(ctx, companyID, domaidiag.KindClient, ev.Login)
		if err != nil {
			return vaultErrResult(targets)
		}
		reason, err := s.pseudo.ScrubTextWithTerms(ctx, companyID, ev.Reason, known)
		if err != nil {
			return vaultErrResult(targets)
		}
		rows = append(rows, outEvent{
			Tipo: ev.Kind, Equipamento: idToAlias[ev.DeviceID], Em: ev.At,
			Fim: ev.EndedAt, Cliente: loginAlias, Motivo: reason, Contagem: ev.Count,
		})
	}
	payload := map[string]any{"aviso_dados_nao_confiaveis": untrustedNotice, "eventos": rows}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolLog(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	dev, alias, code := s.resolveTargetDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	since := time.Duration(max(int64(0), args.DesdeSegundos)) * time.Second
	rows, code := s.cfg.Reader.ListLog(ctx, companyID, dev.ID, since, args.Categoria, args.SomenteProblemas)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler log"), []string{alias}, code, "falha ao ler log"
	}
	snapshot, err := s.cfg.Preparation.get(ctx, s.cfg.Reader, companyID, s.cfg.Now)
	if err != nil {
		return vocabularyError()
	}
	known := snapshot.terms
	type outRow struct {
		Em        string `json:"em"`
		Categoria string `json:"categoria"`
		Nivel     string `json:"nivel"`
		Mensagem  string `json:"mensagem"`
	}
	out := make([]outRow, 0, len(rows))
	for _, r := range rows {
		msg, err := s.pseudo.ScrubTextWithTerms(ctx, companyID, r.Message, known)
		if err != nil {
			return vaultErrResult([]string{alias})
		}
		out = append(out, outRow{Em: r.At, Categoria: r.Category, Nivel: r.Severity, Mensagem: msg})
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamento":                alias,
		"linhas":                     out,
	}
	return jsonToolResult(payload, false), []string{alias}, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolHealth(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	dev, alias, code := s.resolveTargetDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	health, code := s.cfg.Reader.ReadHealth(ctx, companyID, dev.ID)
	if code != domaidiag.CodeOK || health == nil {
		return errorToolResult(code, "Saude indisponivel"), []string{alias}, code, "saude indisponivel"
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamento":                alias,
		"modelo":                     health.Model,
		"versao":                     health.Version,
		"uptime":                     health.Uptime,
		"ultimo_reinicio":            health.LastReboot,
		"cpu":                        health.CPU,
		"contagens":                  health.Counts,
	}
	return jsonToolResult(payload, false), []string{alias}, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolPPPoE(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: raw device slice is not needed for PPPoE session listing.
	_, idToAlias, aliasToDev, code := s.resolveCompanyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	deviceID, targets := "", []string{}
	if strings.TrimSpace(args.Equipamento) != "" {
		dev, ok := aliasToDev[strings.TrimSpace(args.Equipamento)]
		if !ok {
			return errorToolResult(domaidiag.CodeInvalid, "Equipamento nao encontrado"), nil, domaidiag.CodeInvalid, "equipamento nao encontrado"
		}
		deviceID = dev.ID
		targets = append(targets, strings.TrimSpace(args.Equipamento))
	}
	sessions, code := s.cfg.Reader.ListPPPoESessions(ctx, companyID, deviceID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler sessoes PPPoE"), targets, code, "falha ao ler sessoes PPPoE"
	}
	type outSession struct {
		Equipamento string `json:"equipamento,omitempty"`
		Cliente     string `json:"cliente"`
		IP          string `json:"ip,omitempty"`
		MAC         string `json:"mac,omitempty"`
		Uptime      string `json:"uptime,omitempty"`
		Estado      string `json:"estado,omitempty"`
	}
	out := make([]outSession, 0, len(sessions))
	for _, sess := range sessions {
		cli, err := s.pseudo.Pseudonymize(ctx, companyID, domaidiag.KindClient, sess.Login)
		if err != nil {
			return vaultErrResult(targets)
		}
		ip, err := s.pseudo.Pseudonymize(ctx, companyID, domaidiag.KindIP, sess.Address)
		if err != nil {
			return vaultErrResult(targets)
		}
		mac, err := s.pseudo.Pseudonymize(ctx, companyID, domaidiag.KindMAC, sess.CallerID)
		if err != nil {
			return vaultErrResult(targets)
		}
		out = append(out, outSession{
			Equipamento: idToAlias[sess.DeviceID], Cliente: cli, IP: ip, MAC: mac, Uptime: sess.Uptime, Estado: sess.State,
		})
	}
	payload := map[string]any{"aviso_dados_nao_confiaveis": untrustedNotice, "sessoes": out}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolPresence(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	// ignored: raw device slice is not needed for presence listing.
	_, idToAlias, aliasToDev, code := s.resolveCompanyDevices(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao listar equipamentos"), nil, code, "falha ao listar equipamentos"
	}
	filterID := ""
	targets := []string{}
	if strings.TrimSpace(args.Equipamento) != "" {
		dev, ok := aliasToDev[strings.TrimSpace(args.Equipamento)]
		if !ok {
			return errorToolResult(domaidiag.CodeInvalid, "Equipamento nao encontrado"), nil, domaidiag.CodeInvalid, "equipamento nao encontrado"
		}
		filterID = dev.ID
		targets = append(targets, strings.TrimSpace(args.Equipamento))
	}
	items, code := s.cfg.Reader.ListPresence(ctx, companyID)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Falha ao ler presenca"), targets, code, "falha ao ler presenca"
	}
	type outPresence struct {
		Equipamento string  `json:"equipamento"`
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
		alias := idToAlias[it.DeviceID]
		out = append(out, outPresence{
			Equipamento: alias, Estado: it.State, Desde: it.Since, LatenciaMS: it.LatencyMS, Ativo: it.Active,
		})
	}
	payload := map[string]any{"aviso_dados_nao_confiaveis": untrustedNotice, "presenca": out}
	return jsonToolResult(payload, false), targets, domaidiag.CodeOK, ""
}

func (s *MCPServer) toolReadNow(
	ctx context.Context, companyID string, args toolArgs,
) (ToolResult, []string, domaidiag.Code, string) {
	dev, alias, code := s.resolveTargetDevice(ctx, companyID, args.Equipamento)
	if code != domaidiag.CodeOK {
		return errorToolResult(code, "Equipamento nao encontrado"), nil, code, "equipamento nao encontrado"
	}
	spec, ok := domaidiag.ResolveLiveCommand(args.Comando)
	if !ok {
		return errorToolResult(domaidiag.CodeBlocked, "Comando fora da lista fechada de leitura"),
			[]string{alias}, domaidiag.CodeBlocked, "comando fora da lista fechada"
	}
	allowed, limitReason, limitErr := s.allowLiveRead(ctx, companyID, dev.ID)
	if limitErr != nil {
		return errorToolResult(domaidiag.CodeUnavailable, "Falha ao verificar limite de leitura"),
			[]string{alias}, domaidiag.CodeUnavailable, "falha ao verificar limite"
	}
	if !allowed {
		return errorToolResult(domaidiag.CodeRateLimited, limitReason),
			[]string{alias}, domaidiag.CodeRateLimited, limitReason
	}
	rawOut, runCode := s.cfg.Reader.RunLiveCommand(ctx, companyID, dev.ID, spec)
	if runCode != domaidiag.CodeOK {
		return errorToolResult(runCode, "Falha na leitura ao vivo"), []string{alias}, runCode, "falha na leitura ao vivo"
	}
	snapshot, err := s.cfg.Preparation.get(ctx, s.cfg.Reader, companyID, s.cfg.Now)
	if err != nil {
		return vocabularyError()
	}
	known := snapshot.terms
	scrubbed, err := s.pseudo.ScrubTextWithTerms(ctx, companyID, rawOut, known)
	if err != nil {
		return errorToolResult(domaidiag.CodeVaultUnavailable, "Cofre indisponivel"),
			[]string{alias}, domaidiag.CodeVaultUnavailable, "cofre indisponivel"
	}
	payload := map[string]any{
		"aviso_dados_nao_confiaveis": untrustedNotice,
		"equipamento":                alias,
		"comando_id":                 spec.ID,
		"saida":                      scrubbed,
	}
	return jsonToolResult(payload, false), []string{alias}, domaidiag.CodeOK, ""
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

func vaultErrResult(targets []string) (ToolResult, []string, domaidiag.Code, string) {
	return errorToolResult(domaidiag.CodeVaultUnavailable, "Cofre indisponivel"),
		targets, domaidiag.CodeVaultUnavailable, "cofre indisponivel"
}
