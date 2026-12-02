package aidiag

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	domaidiag "infradesktop/internal/modules/aidiag"
)

type BindingCheck struct {
	Step   int    `json:"step"`
	Detail string `json:"detail"`
}

func TestBinding(
	ctx context.Context, binding ProviderBinding, binary string, report func(BindingCheck),
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, DefaultAskTimeout)
	defer cancel()
	report(BindingCheck{Step: 1})
	version, err := runProviderCheck(ctx, string(binding.Provider), "--version")
	if err != nil || version == "" {
		return "", fmt.Errorf("CLI %s indisponível. Instale a CLI e teste de novo", binding.Provider)
	}
	report(BindingCheck{Step: 1, Detail: version})
	report(BindingCheck{Step: 2})
	if !subscriptionLogin(ctx, binding.Provider) {
		return "", fmt.Errorf("sem login. Abra um terminal, rode %s e entre com a sua conta", binding.Provider)
	}
	report(BindingCheck{Step: 2, Detail: "Login da assinatura confere"})
	return testMCPAndQuestion(ctx, binding, binary, report)
}

func runProviderCheck(ctx context.Context, binary string, args ...string) (string, error) {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(checkCtx, binary, args...)
	cmd.Env = subscriptionEnv(os.Environ())
	out := &limitedBuffer{limit: 16 * 1024}
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

func subscriptionLogin(ctx context.Context, provider domaidiag.Provider) bool {
	switch provider {
	case domaidiag.ProviderClaude:
		raw, err := runProviderCheck(ctx, "claude", "auth", "status", "--json")
		var status struct {
			LoggedIn   bool   `json:"loggedIn"`
			AuthMethod string `json:"authMethod"`
		}
		return err == nil && json.Unmarshal([]byte(raw), &status) == nil &&
			status.LoggedIn && status.AuthMethod == "claude.ai"
	case domaidiag.ProviderCodex:
		raw, err := runProviderCheck(ctx, "codex", "login", "status")
		// Codex writes login status to stderr.
		if err == nil && strings.Contains(raw, "Logged in using ChatGPT") {
			return true
		}
		checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(checkCtx, "codex", "login", "status")
		cmd.Env = subscriptionEnv(os.Environ())
		out, err := cmd.CombinedOutput()
		return err == nil && strings.Contains(string(out), "Logged in using ChatGPT")
	case domaidiag.ProviderAgy:
		home, err := os.UserHomeDir()
		return err == nil && hasAgyLogin(home)
	default:
		return false
	}
}

func testMCPAndQuestion(
	ctx context.Context, binding ProviderBinding, binary string, report func(BindingCheck),
) (string, error) {
	report(BindingCheck{Step: 3})
	server := NewMCPServer(MCPServerConfig{})
	count, err := probeMCP(ctx, binary, server)
	if err != nil {
		return "", errors.New("MCP do InfraNet não respondeu. Confira a instalação")
	}
	report(BindingCheck{Step: 3, Detail: fmt.Sprintf("MCP do InfraNet respondeu (%d ferramentas)", count)})
	report(BindingCheck{Step: 4})
	connector := NewCLIConnector(nil, nil)
	answer, err := connector.runProvider(ctx, AskRequest{
		Provider: binding.Provider, Model: binding.Model, Effort: binding.Effort, MCPBinary: binary, MCP: server,
	}, "Responda apenas com a palavra Pronto. Esta é uma pergunta de teste sem dados da rede.")
	if err != nil {
		return "", err
	}
	return answer, nil
}

func probeMCP(ctx context.Context, binary string, server *MCPServer) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	bridge, err := server.ListenBridge(ctx)
	if err != nil {
		return 0, err
	}
	defer bridge.Close()
	cmd := exec.CommandContext(ctx, binary, bridge.Args()...)
	cmd.Stdin = strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\"}\n" +
		"{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n")
	out, err := cmd.Output()
	if err != nil {
		return 0, err
	}
	return probeToolCount(out)
}

func probeToolCount(out []byte) (int, error) {
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var result struct {
			ID     int `json:"id"`
			Result struct {
				Tools []toolDef `json:"tools"`
			} `json:"result"`
		}
		if err := dec.Decode(&result); err != nil {
			return 0, err
		}
		if result.ID == 2 && len(result.Result.Tools) == len(productTools()) {
			return len(result.Result.Tools), nil
		}
	}
	return 0, errors.New("lista de ferramentas ausente")
}

func ProductToolNames() []string {
	tools := productTools()
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	return names
}
