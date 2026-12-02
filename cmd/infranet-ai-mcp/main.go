package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"infradesktop/internal/adapters/aidiag"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/composition"
	"infradesktop/internal/modules/access"
	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/foundation"
)

type mcpFlags struct {
	runtimeDir  string
	sessionDir  string
	clientState string
	provider    string
	model       string
	queryID     string
	userName    string
	userRole    string
	companyID   string
}

func main() {
	if os.Getuid() == 0 {
		fmt.Fprintln(os.Stderr, "infranet-ai-mcp requer o usuario do aplicativo, nunca root")
		os.Exit(1)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "sessao stdio encerrada:", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 3 && os.Args[1] == aidiag.MCPBridgeFlag {
		return aidiag.RelayMCPBridge(os.Args[2], os.Stdin, os.Stdout)
	}
	f := parseFlags()
	provider, ok := domaidiag.NormalizeProvider(f.provider)
	if !ok {
		provider = domaidiag.ProviderClaude
	}
	uid := uint32(os.Getuid())
	client := ipc.NewAIDiagnosticClient(f.runtimeDir, f.sessionDir, f.clientState, uid, f.companyID)
	defer client.Close()
	newLocalClient := func() *ipc.InspectClient {
		return ipc.NewInspectClient(f.runtimeDir, f.sessionDir, f.clientState, uid)
	}
	diagStore := aidiag.NewIPCDiagStore(newLocalClient)
	srv := aidiag.NewMCPServer(aidiag.MCPServerConfig{
		Pseudonyms:        diagStore,
		Audit:             diagStore,
		Limiter:           diagStore,
		Reader:            aidiag.NewScopedIPCReader(client),
		Provider:          provider,
		Model:             f.model,
		QueryID:           f.queryID,
		ExpectedCompanyID: f.companyID,
		Session: func(ctx context.Context) domaidiag.SessionContext {
			return resolveDesktopSession(ctx, client, diagStore, f)
		},
	})
	return srv.Serve(context.Background(), os.Stdin, os.Stdout)
}

func parseFlags() mcpFlags {
	var f mcpFlags
	flag.StringVar(&f.runtimeDir, "runtime", composition.RuntimePath(), "diretorio runtime do daemon")
	flag.StringVar(&f.sessionDir, "session-dir", os.Getenv("XDG_RUNTIME_DIR"), "diretorio de sessao")
	flag.StringVar(&f.clientState, "client-state", composition.ClientStatePath(), "diretorio local do cliente")
	flag.StringVar(&f.provider, "provider", string(domaidiag.ProviderClaude), "provedor da CLI")
	flag.StringVar(&f.model, "model", "", "modelo da CLI")
	flag.StringVar(&f.queryID, "query-id", "", "identificador da consulta")
	flag.StringVar(&f.userName, "user-name", "", "usuario InfraNet autenticado")
	flag.StringVar(&f.userRole, "user-role", "", "papel do usuario InfraNet")
	flag.StringVar(&f.companyID, "company-id", "", "empresa aberta na consulta")
	flag.Parse()
	return f
}

func resolveDesktopSession(
	ctx context.Context,
	c *ipc.InspectClient,
	diagStore *aidiag.IPCDiagStore,
	f mcpFlags,
) domaidiag.SessionContext {
	st, code := c.Status(ctx)
	if code != foundation.OK || !st.Authenticated || st.CompanyID == "" {
		return domaidiag.SessionContext{LocalPC: true}
	}
	userName := strings.TrimSpace(f.userName)
	role, roleOK := parseRole(f.userRole)
	if userName == "" || !roleOK {
		// ignored: active company is read from live inspect status above.
		daemonUser, daemonRole, _, sessCode := diagStore.SessionInfo(ctx)
		if sessCode != foundation.OK {
			return domaidiag.SessionContext{LocalPC: true}
		}
		if userName == "" {
			userName = strings.TrimSpace(daemonUser)
		}
		if !roleOK {
			if parsed, ok := parseRole(daemonRole); ok {
				role = parsed
				roleOK = true
			}
		}
	}
	if userName == "" || !roleOK {
		return domaidiag.SessionContext{LocalPC: true}
	}
	return domaidiag.SessionContext{
		Authenticated: true,
		UserName:      userName,
		Role:          role,
		CompanyID:     st.CompanyID,
		LocalPC:       true,
	}
}

func parseRole(raw string) (access.Role, bool) {
	switch strings.TrimSpace(raw) {
	case string(access.RoleAdmin):
		return access.RoleAdmin, true
	case string(access.RoleTechnician):
		return access.RoleTechnician, true
	default:
		return "", false
	}
}
