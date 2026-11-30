package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/composition"
	"infradesktop/internal/modules/foundation"
)

const loginMessage = "Faça login no terminal: `infranet-inspect login`"

type request struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	Version string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type inspectServer struct {
	client func() *ipc.InspectClient
	smoke  func(context.Context) (json.RawMessage, error)
}

func main() {
	if os.Getuid() == 0 || len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "infranet-inspect-mcp requer o usuário do aplicativo e nenhum argumento")
		os.Exit(1)
	}
	server := inspectServer{
		client: func() *ipc.InspectClient {
			return ipc.NewDesktopInspectClient(
				composition.RuntimePath(), os.Getenv("XDG_RUNTIME_DIR"),
				composition.ClientStatePath(), uint32(os.Getuid()),
			)
		},
		smoke: runSmoke,
	}
	if err := server.serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "sessão stdio encerrada:", err)
		os.Exit(1)
	}
}

func (s inspectServer) serve(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		if resp := s.handle(ctx, scanner.Bytes()); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func (s inspectServer) handle(ctx context.Context, line []byte) *response {
	r := response{Version: "2.0"}
	var q request
	if json.Unmarshal(line, &q) != nil {
		r.Error = &rpcError{-32700, "JSON inválido"}
		return &r
	}
	r.ID = q.ID
	if q.Version != "2.0" || q.Method == "" {
		r.Error = &rpcError{-32600, "Requisição inválida"}
		return &r
	}
	if len(q.ID) == 0 {
		return nil
	}
	switch q.Method {
	case "initialize":
		r.Result = initialize(q.Params)
	case "ping":
		r.Result = struct{}{}
	case "tools/list":
		r.Result = map[string]any{"tools": inspectTools}
	case "tools/call":
		r.Result = s.call(ctx, q.Params)
	default:
		r.Error = &rpcError{-32601, "Método indisponível"}
	}
	return &r
}

func initialize(raw json.RawMessage) map[string]any {
	var in struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	// ignored: requests without a supported protocol get the server default.
	_ = json.Unmarshal(raw, &in)
	switch in.ProtocolVersion {
	case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
	default:
		in.ProtocolVersion = "2025-06-18"
	}
	return map[string]any{
		"protocolVersion": in.ProtocolVersion,
		"capabilities":    map[string]any{"tools": struct{}{}},
		"serverInfo":      map[string]string{"name": "infranet-inspect", "version": ipc.ProductVersion},
	}
}

func resultText(text string, failed bool) toolResult {
	return toolResult{Content: []textContent{{Type: "text", Text: text}}, IsError: failed}
}

func resultJSON(value any, failed bool) toolResult {
	body, err := json.Marshal(value)
	if err != nil {
		return resultText("Falha ao codificar o resultado", true)
	}
	return resultText(string(body), failed)
}

func resultCode(code foundation.Code) toolResult {
	if code == foundation.Unauthenticated {
		return resultText(loginMessage, true)
	}
	return resultJSON(map[string]foundation.Code{"code": code}, true)
}
