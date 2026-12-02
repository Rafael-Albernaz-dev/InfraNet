package aidiag

import (
	"strconv"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
)

func (s *MCPServer) beginTool(name domaidiag.ToolName, args toolArgs) func() {
	if s.cfg.Progress == nil || !knownTool(name) {
		return func() {}
	}
	progress := Progress{Phase: PhaseTool, Tool: string(name), Target: "Toda a empresa"}
	if target := strings.TrimSpace(args.Equipamento); target != "" {
		progress.Target = "Alvo inválido"
		if strings.HasPrefix(target, "equip-") && aliasTokenRe.FindString(target) == target {
			progress.Target = target
		}
	}
	if args.DesdeSegundos > 0 {
		progress.Window = strconv.FormatInt(min(args.DesdeSegundos, 365*86400), 10) + " s"
	}
	s.cfg.Progress(progress)
	return func() {
		progress.Done = true
		s.cfg.Progress(progress)
	}
}

func knownTool(name domaidiag.ToolName) bool {
	switch name {
	case domaidiag.ToolSummary, domaidiag.ToolEvents, domaidiag.ToolLog, domaidiag.ToolHealth,
		domaidiag.ToolPPPoE, domaidiag.ToolPresence, domaidiag.ToolReadNow:
		return true
	default:
		return false
	}
}

func vocabularyError() (ToolResult, []string, domaidiag.Code, string) {
	code := domaidiag.CodeUnavailable
	return errorToolResult(code, "Vocabulário da empresa indisponível"), nil, code, "preparo indisponível"
}
