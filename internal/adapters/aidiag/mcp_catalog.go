package aidiag

import (
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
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
	InicioUnix       int64  `json:"inicio_unix,omitempty"`
	FimUnix          int64  `json:"fim_unix,omitempty"`
	Janela           string `json:"janela,omitempty"`
	Tipo             string `json:"tipo,omitempty"`
	Categoria        string `json:"categoria,omitempty"`
	SomenteProblemas bool   `json:"somente_problemas,omitempty"`
}

func productTools() []toolDef {
	return []toolDef{
		makeToolDef(domaidiag.ToolSummary, "Resumo dos equipamentos da empresa"),
		makeToolDef(domaidiag.ToolEvents, "Eventos da rede e quedas PPP",
			"equipamento?", "desde_segundos?", "inicio_unix?", "fim_unix?", "janela?", "tipo?"),
		makeToolDef(domaidiag.ToolLog, "Log local classificado do equipamento",
			"equipamento", "desde_segundos?", "inicio_unix?", "fim_unix?", "janela?", "categoria?", "somente_problemas?"),
		makeToolDef(domaidiag.ToolHealth, "Saude e recursos do equipamento",
			"equipamento", "inicio_unix?", "fim_unix?", "janela?"),
		makeToolDef(domaidiag.ToolPPPoE, "Sessoes PPPoE gravadas",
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
		case "desde_segundos", "inicio_unix", "fim_unix":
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
