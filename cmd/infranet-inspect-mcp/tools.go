package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/modules/terminal"
)

type tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema schema          `json:"inputSchema"`
	Annotations map[string]bool `json:"annotations"`
}

type schema struct {
	Type       string                       `json:"type"`
	Properties map[string]map[string]string `json:"properties"`
	Required   []string                     `json:"required,omitempty"`
	Additional bool                         `json:"additionalProperties"`
}

var inspectTools = []tool{
	newTool("status", "Estado do daemon e da sessão"),
	newTool("devices", "IDs opacos, papéis e estados dos equipamentos"),
	newTool("device", "Detalhe operacional anonimizado", "target"),
	newTool("view", "Resumo e idade das fontes da ficha", "target"),
	newTool("events", "Linha do tempo de equipamento e rede", "target?", "network?", "since_seconds?", "kind?"),
	newTool("log", "Categorias, níveis e recorrências do log local do equipamento", "target", "since_seconds?", "category?", "problems?"),
	newTool("exec", "Executa um comando de diagnóstico autorizado pelo daemon", "target", "command"),
	newTool("probe", "Executa uma sonda fixa pelo daemon", "target", "probe"),
	newTool(string(equipment.TransportSSH), "Metadados da última tentativa SSH registrada", "target"),
	newTool("smoke", "Regressão real com resultados automáticos e etapas manuais"),
	newTool("read", "Leitura local gravada, sem comando no equipamento: "+
		"monitoring (séries de 24 h) ou ppp-context (motivo do túnel e plano por contagem)", "target", "scope"),
	newTool("atlas_preview", "Resumo da prévia de envio para o Atlas (v1), sem enviar nem expor logins ou MACs"),
}

func newTool(name, description string, fields ...string) tool {
	input := schema{Type: "object", Properties: map[string]map[string]string{}}
	for _, key := range fields {
		if key[len(key)-1] == '?' {
			key = key[:len(key)-1]
		} else {
			input.Required = append(input.Required, key)
		}
		kind := "string"
		switch key {
		case "network", "problems":
			kind = "boolean"
		case "since_seconds":
			kind = "integer"
		}
		input.Properties[key] = map[string]string{"type": kind}
	}
	return tool{Name: name, Description: description, InputSchema: input,
		Annotations: map[string]bool{"readOnlyHint": true, "openWorldHint": name == "probe" || name == "exec"}}
}

type arguments struct {
	Command      string `json:"command"`
	Target       string `json:"target"`
	Probe        string `json:"probe"`
	Kind         string `json:"kind"`
	SinceSeconds int64  `json:"since_seconds"`
	Network      bool   `json:"network"`
	Category     string `json:"category"`
	Problems     bool   `json:"problems"`
	Scope        string `json:"scope"`
}

func (s inspectServer) call(ctx context.Context, raw json.RawMessage) toolResult {
	var in struct {
		Name      string                     `json:"name"`
		Meta      json.RawMessage            `json:"_meta"`
		Arguments map[string]json.RawMessage `json:"arguments"`
	}
	if !decodeStrict(raw, &in) {
		return resultText("Parâmetros inválidos", true)
	}
	args, valid := validateTool(in.Name, in.Arguments)
	if !valid {
		return resultText("Ferramenta ou argumentos indisponíveis", true)
	}
	client := s.client()
	defer client.Close()
	status, code := client.Status(ctx)
	if code != foundation.OK {
		return resultCode(code)
	}
	if !status.Authenticated {
		return resultText(loginMessage, true)
	}
	if in.Name == "status" {
		status.CompanyID, status.CompanyName, status.Instance = "", "", ""
		return resultJSON(status, false)
	}
	if in.Name == "smoke" {
		body, err := s.smoke(ctx)
		if err != nil {
			return resultText("Smoke indisponível", true)
		}
		return resultJSON(body, false)
	}
	return inspectTool(ctx, client, in.Name, args)
}

func validateTool(name string, values map[string]json.RawMessage) (arguments, bool) {
	for _, t := range inspectTools {
		if name == t.Name {
			return decodeArguments(t.InputSchema, values)
		}
	}
	return arguments{}, false
}

func decodeArguments(s schema, values map[string]json.RawMessage) (arguments, bool) {
	var out arguments
	for key, raw := range values {
		if s.Properties[key] == nil || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return out, false
		}
	}
	for _, key := range s.Required {
		if len(values[key]) == 0 {
			return out, false
		}
	}
	body, err := json.Marshal(values)
	if err != nil || json.Unmarshal(body, &out) != nil {
		return out, false
	}
	const maxSeconds = 365 * 24 * 3600
	valid := len(out.Target) <= 256 && len(out.Command) <= terminal.MaxCommandBytes && len(out.Probe) <= 64 && len(out.Kind) <= 64 &&
		len(out.Category) <= 64 && len(out.Scope) <= 32 && out.SinceSeconds >= 0 && out.SinceSeconds <= maxSeconds
	return out, valid
}

func decodeStrict(raw json.RawMessage, destination any) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(destination) != nil {
		return false
	}
	var trailing any
	return errors.Is(dec.Decode(&trailing), io.EOF)
}

func inspectTool(ctx context.Context, c *ipc.InspectClient, name string, args arguments) toolResult {
	since := time.Duration(args.SinceSeconds) * time.Second
	switch name {
	case "devices":
		rows, code := c.Devices(ctx, "", "", false)
		for i := range rows {
			rows[i] = anonymousDevice(rows[i])
		}
		return reply(rows, code)
	case "device":
		row, code := c.Device(ctx, args.Target, false)
		if row != nil {
			row.InspectDeviceSummary = anonymousDevice(row.InspectDeviceSummary)
			row.Model, row.Version, row.Uptime, row.MaskedClients = "", "", "", nil
		}
		return reply(row, code)
	case "view":
		view, code := c.View(ctx, args.Target)
		return reply(view, code)
	case "atlas_preview":
		return atlasPreviewTool(ctx, c)
	case "read":
		return localReadTool(ctx, c, args)
	case string(equipment.TransportSSH):
		snapshot, code := c.SSH(ctx, args.Target)
		return reply(snapshot, code)
	case "exec":
		return execTool(ctx, c, args)
	case "probe":
		return probeTool(ctx, c, args)
	case "events":
		return eventTool(ctx, c, args, since)
	case "log":
		rows, code := c.Log(ctx, args.Target, since, args.Category, args.Problems)
		for i := range rows {
			rows[i].Message = ""
		}
		return reply(rows, code)
	default:
		return resultText("Ferramenta indisponível", true)
	}
}

// localReadTool keeps the agent surface local-only: the SSH-backed read scopes stay in the CLI.
func localReadTool(ctx context.Context, c *ipc.InspectClient, args arguments) toolResult {
	if !ipc.InspectReadIsLocal(args.Scope) {
		return resultText("Escopo indisponível: use monitoring ou ppp-context", true)
	}
	report, code := c.Read(ctx, args.Target, args.Scope, false)
	if report != nil {
		report.DeviceName, report.Address, report.Items = "", "", nil
	}
	return reply(report, code)
}

func probeTool(ctx context.Context, c *ipc.InspectClient, args arguments) toolResult {
	report, code := c.Probe(ctx, args.Target, args.Probe)
	if len(report.Available) != 0 || report.ProbeResult != nil {
		return resultJSON(report, report.ProbeResult == nil || foundation.Code(report.Code) != foundation.OK)
	}
	return reply(report, code)
}

func atlasPreviewTool(ctx context.Context, c *ipc.InspectClient) toolResult {
	preview, code := c.AtlasPreview(ctx)
	if preview != nil {
		return reply(preview.Summary, code)
	}
	return reply(nil, code)
}

func anonymousDevice(d ipc.InspectDeviceSummary) ipc.InspectDeviceSummary {
	d.Name, d.Address, d.Group, d.LastErrorReason = "", "", "", ""
	return d
}

func eventTool(ctx context.Context, c *ipc.InspectClient, args arguments, since time.Duration) toolResult {
	if args.Network {
		events, code := c.NetworkEvents(ctx, args.Target, since, args.Kind)
		return reply(anonymousEvents(events), code)
	}
	events, code := c.Events(ctx, args.Target, since, args.Kind, false)
	return reply(anonymousEvents(events), code)
}

func anonymousEvents(events []ipc.InspectEvent) []ipc.InspectEvent {
	for i := range events {
		if events[i].DeviceID != "" {
			events[i].Reason = ""
		}
	}
	return events
}

func reply(v any, code foundation.Code) toolResult {
	if code != foundation.OK {
		return resultCode(code)
	}
	return resultJSON(v, false)
}

func runSmoke(ctx context.Context) (json.RawMessage, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	inspect := filepath.Join(filepath.Dir(exe), "infranet-inspect")
	cmd := exec.CommandContext(ctx, inspect, "smoke", "--json", "--output", "-")
	cmd.Dir = "/"
	body, err := cmd.Output()
	var status *exec.ExitError
	if errors.As(err, &status) && status.ExitCode() == 1 && json.Valid(body) {
		err = nil
	}
	if err == nil && !json.Valid(body) {
		err = errors.New("invalid smoke report")
	}
	return body, err
}

func execTool(ctx context.Context, c *ipc.InspectClient, args arguments) toolResult {
	report, code := c.Exec(ctx, args.Target, args.Command)
	if report.ProbeResult != nil {
		return resultJSON(report, foundation.Code(report.Code) != foundation.OK)
	}
	return reply(report, code)
}
