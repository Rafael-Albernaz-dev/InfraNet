package aidiag

import (
	"strconv"

	domaidiag "infradesktop/internal/modules/aidiag"
)

func (s *MCPServer) beginTool(name domaidiag.ToolName, args toolArgs) func(domaidiag.Code) {
	if s.cfg.Progress == nil {
		return func(domaidiag.Code) {}
	}
	progress := toolProgress(name)
	progress.Target = sanitizeProgressText(args.Equipamento)
	if progress.Target == "" {
		progress.Target = "Toda a empresa"
	}
	if args.DesdeSegundos > 0 {
		progress.Window = strconv.FormatInt(min(args.DesdeSegundos, 365*86400), 10) + " s"
	}
	s.cfg.Progress(progress)
	return func(code domaidiag.Code) { s.finishTool(progress, code) }
}

func (s *MCPServer) failTool(name domaidiag.ToolName, code domaidiag.Code, reason string) ToolResult {
	if s.cfg.Progress != nil {
		s.finishTool(toolProgress(name), code)
	}
	return errorToolResult(code, reason)
}

func (s *MCPServer) finishTool(progress Progress, code domaidiag.Code) {
	progress.Done = true
	if code != domaidiag.CodeOK {
		progress.toolFailed = true
		progress.Target = "erro " + string(code)
		progress.Window = ""
	}
	s.cfg.Progress(progress)
}

func toolProgress(name domaidiag.ToolName) Progress {
	label := sanitizeProgressText(string(name))
	if label == "" {
		label = "tools/call"
	}
	return Progress{Phase: PhaseTool, Tool: label}
}

func sanitizeProgressText(text string) string {
	clean := compactDiagnostic(FilterSecrets(text))
	if runes := []rune(clean); len(runes) > 80 {
		return string(runes[:80])
	}
	return clean
}
