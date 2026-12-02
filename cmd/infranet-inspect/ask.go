package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

func runAskCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) == 0 || strings.TrimSpace(strings.Join(args, " ")) == "" {
		fmt.Fprintln(opts.stderr, `usage: infranet-inspect ask --provider <claude|codex|agy> [--model <m>] "<pergunta>"`)
		return 2
	}
	providerRaw := opts.provider
	if providerRaw == "" {
		providerRaw = string(domaidiag.ProviderClaude)
	}
	provider, ok := domaidiag.NormalizeProvider(providerRaw)
	if !ok {
		fmt.Fprintf(opts.stderr, "provedor %q invalido; use claude, codex ou agy\n", providerRaw)
		return 2
	}
	st, code := client.Status(ctx)
	if code != foundation.OK {
		return printError(opts, code, "status failed")
	}
	if !st.Authenticated || st.CompanyID == "" {
		fmt.Fprintln(opts.stderr, "sessao nao autenticada; faca login antes de perguntar a IA")
		return 1
	}
	mcpBin, err := resolveProductMCPBinary(opts.mcpBinary)
	if err != nil {
		fmt.Fprintln(opts.stderr, err.Error())
		return 1
	}
	return executeAskCmd(ctx, st, provider, mcpBin, strings.Join(args, " "), opts)
}

func executeAskCmd(
	ctx context.Context, st ipc.InspectStatus, provider domaidiag.Provider, mcpBin, question string, opts cliOptions,
) int {
	uid := uint32(os.Getuid())
	newLocalClient := func() *ipc.InspectClient {
		return ipc.NewInspectClient(opts.runtimeDir, opts.sessionDir, opts.clientStateDir, uid)
	}
	newDataClient := func() *ipc.InspectClient {
		return ipc.NewDesktopInspectClient(opts.runtimeDir, opts.sessionDir, opts.clientStateDir, uid)
	}
	diagStore := aidiag.NewIPCDiagStore(newLocalClient)
	// ignored: active company is already verified in st.CompanyID.
	userName, userRole, _, sessCode := diagStore.SessionInfo(ctx)
	if sessCode != foundation.OK || strings.TrimSpace(userName) == "" {
		fmt.Fprintln(opts.stderr, "sessao nao autenticada no daemon local; faca login antes de perguntar a IA")
		return 1
	}
	role := access.RoleAdmin
	if userRole == string(access.RoleTechnician) {
		role = access.RoleTechnician
	}
	queryID := uuid.NewString()
	mcpArgs := []string{
		"--runtime", opts.runtimeDir,
		"--session-dir", opts.sessionDir,
		"--client-state", opts.clientStateDir,
		"--provider", string(provider),
		"--query-id", queryID,
		"--user-name", userName,
		"--user-role", string(role),
		"--company-id", st.CompanyID,
	}
	if opts.model != "" {
		mcpArgs = append(mcpArgs, "--model", opts.model)
	}
	reader := aidiag.NewIPCReader(newDataClient)
	connector := aidiag.NewCLIConnector(aidiag.NewPseudonymizer(diagStore), diagStore)
	connector.SetReader(reader)
	resp, err := connector.Ask(ctx, aidiag.AskRequest{
		QueryID:  queryID,
		Provider: provider,
		Model:    opts.model,
		Question: question,
		Session: domaidiag.SessionContext{
			Authenticated: true,
			UserName:      userName,
			Role:          role,
			CompanyID:     st.CompanyID,
			LocalPC:       true,
		},
		Reader:    reader,
		MCPBinary: mcpBin,
		MCPArgs:   mcpArgs,
	})
	if err != nil {
		fmt.Fprintln(opts.stderr, err.Error())
		return 1
	}
	if opts.jsonOut {
		return writeJSON(opts.stdout, resp)
	}
	fmt.Fprintln(opts.stdout, resp.Answer)
	return 0
}

func resolveProductMCPBinary(explicit string) (string, error) {
	if explicit != "" {
		// ignored: only file existence of explicit MCP binary is checked.
		if _, err := os.Stat(explicit); err != nil {
			return "", fmt.Errorf("binario MCP %q nao encontrado: %w", explicit, err)
		}
		return explicit, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", errors.New("nao foi possivel localizar o binario infranet-ai-mcp ao lado do aplicativo")
	}
	candidate := filepath.Join(filepath.Dir(exe), "infranet-ai-mcp")
	// ignored: only file existence of sibling MCP binary is checked.
	if _, statErr := os.Stat(candidate); statErr != nil {
		return "", fmt.Errorf("binario infranet-ai-mcp nao encontrado em %s; reinstale o pacote InfraDesktop", candidate)
	}
	return candidate, nil
}
