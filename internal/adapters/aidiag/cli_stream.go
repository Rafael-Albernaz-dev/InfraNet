package aidiag

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
)

type providerStream struct {
	out        io.Writer
	req        AskRequest
	pending    []byte
	started    bool
	writing    bool
	seenDenied map[string]bool
}

func newProviderStream(out io.Writer, req AskRequest) io.Writer {
	return &providerStream{out: out, req: req, seenDenied: map[string]bool{}}
}

func (s *providerStream) Write(p []byte) (int, error) {
	n, err := s.out.Write(p)
	if err != nil || s.req.Progress == nil {
		return n, err
	}
	s.pending = append(s.pending, p...)
	for {
		line, tail, ok := bytes.Cut(s.pending, []byte("\n"))
		if !ok {
			break
		}
		s.reportLine(line)
		s.pending = tail
	}
	return n, nil
}

type streamEvent struct {
	Type     string `json:"type"`
	Subtype  string `json:"subtype"`
	Event    string `json:"event"`
	Tool     string `json:"tool"`
	ToolName string `json:"tool_name"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	IsError  bool   `json:"is_error"`
	Item     struct {
		Type   string `json:"type"`
		Name   string `json:"name"`
		Tool   string `json:"tool"`
		Status string `json:"status"`
		Text   string `json:"text"`
	} `json:"item"`
	PermissionDenials []struct {
		ToolName string `json:"tool_name"`
	} `json:"permission_denials"`
	Message struct {
		Content []struct {
			Type     string `json:"type"`
			Name     string `json:"name"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
			IsError  bool   `json:"is_error"`
		} `json:"content"`
	} `json:"message"`
}

func (s *providerStream) reportLine(line []byte) {
	var ev streamEvent
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	if !s.started && s.req.MCP == nil {
		s.started = true
		s.req.report(Progress{Phase: PhaseConnect, Done: true})
	}
	s.reportContentBlocks(ev)
	s.reportDeniedTools(ev)
	if ev.Item.Type == "reasoning" && ev.Type == "item.completed" {
		s.reportThought(ev.Item.Text)
	}
	if ev.Item.Type == "agent_message" || ev.Type == "result" || ev.Event == "result" {
		s.reportWriting()
	}
}

func (s *providerStream) reportContentBlocks(ev streamEvent) {
	for _, content := range ev.Message.Content {
		if content.Type == "thinking" {
			s.reportThought(content.Thinking)
		}
		if content.Type == "tool_use" && isSandboxBlockedTool(content.Name) {
			s.reportDenied(content.Name)
		}
		if content.Type == "text" && strings.TrimSpace(content.Text) != "" {
			s.reportWriting()
		}
	}
}

func (s *providerStream) reportDeniedTools(ev streamEvent) {
	for _, denial := range ev.PermissionDenials {
		if isSandboxBlockedTool(denial.ToolName) {
			s.reportDenied(denial.ToolName)
		}
	}
	for _, candidate := range []string{ev.Tool, ev.ToolName, ev.Name, ev.Item.Tool, ev.Item.Name, ev.Item.Type} {
		if isSandboxBlockedTool(candidate) {
			s.reportDenied(candidate)
		}
	}
}

func (s *providerStream) reportDenied(tool string) {
	key := strings.ToLower(strings.TrimSpace(tool))
	if key == "" || s.seenDenied[key] {
		return
	}
	s.seenDenied[key] = true
	s.req.report(Progress{Phase: PhaseTool, Tool: strings.TrimSpace(tool), Target: "negado", Done: true})
}

func isSandboxBlockedTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "bash", "sh", "shell", "command", "run_command", "command_execution", "execute_command",
		"read", "read_file", "file_read", "view_file", "write", "write_file", "edit", "edit_file",
		"multiedit", "glob", "grep",
		"webfetch", "web_fetch", "websearch", "web_search", "read_url", "execute_url", "search_web", "fetch_url":
		return true
	default:
		return false
	}
}

func (s *providerStream) reportWriting() {
	if !s.writing {
		s.writing = true
		s.req.report(Progress{Phase: PhaseWrite})
	}
}

func (s *providerStream) reportThought(thought string) {
	if s.req.scrubThought == nil {
		return
	}
	if safe := s.req.scrubThought(thought); safe != "" {
		s.req.report(Progress{Thought: safe})
	}
}

func addEffort(args []string, provider domaidiag.Provider, effort string) []string {
	if !ValidEffort(effort) {
		return args
	}
	if provider == domaidiag.ProviderCodex {
		return append(args, "-c", "model_reasoning_effort="+effort)
	}
	return append(args, "--effort", effort)
}
