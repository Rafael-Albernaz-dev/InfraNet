package aidiag

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
)

type providerStream struct {
	out     io.Writer
	req     AskRequest
	pending []byte
	started bool
	writing bool
}

func newProviderStream(out io.Writer, req AskRequest) io.Writer {
	return &providerStream{out: out, req: req}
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
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Event   string `json:"event"`
	Item    struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"item"`
	Message struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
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
	for _, content := range ev.Message.Content {
		if content.Type == "thinking" {
			s.reportThought(content.Thinking)
		}
		if content.Type == "text" && strings.TrimSpace(content.Text) != "" {
			s.reportWriting()
		}
	}
	if ev.Item.Type == "reasoning" && ev.Type == "item.completed" {
		s.reportThought(ev.Item.Text)
	}
	if ev.Item.Type == "agent_message" || ev.Type == "result" || ev.Event == "result" {
		s.reportWriting()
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
