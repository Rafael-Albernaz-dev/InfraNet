package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/atlassync"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

func TestMCPAtlasPreviewReturnsOnlySummaryWithoutLoginOrMAC(t *testing.T) {
	ctx := context.Background()
	_, runtimeDir, sessionDir := startMCPAtlasTestDaemon(t, ctx)
	uid := uint32(os.Getuid())
	server := inspectServer{client: func() *ipc.InspectClient {
		return ipc.NewInspectClient(runtimeDir, sessionDir, "", uid)
	}}
	res := server.call(ctx, json.RawMessage(`{"name":"atlas_preview","arguments":{}}`))
	if res.IsError || len(res.Content) == 0 {
		t.Fatalf("expected OK MCP atlas_preview result, got %+v", res)
	}
	text := res.Content[0].Text
	if strings.Contains(text, "login.sigiloso") || strings.Contains(text, "02:00:00:00:00:01") {
		t.Fatalf("MCP atlas_preview must not expose login or MAC: %s", text)
	}
	var summary atlassync.PreviewSummary
	if err := json.Unmarshal([]byte(text), &summary); err != nil || summary.Sessions != 1 {
		t.Fatalf("expected summary JSON from MCP, got err=%v text=%s", err, text)
	}
}

func startMCPAtlasTestDaemon(t *testing.T, ctx context.Context) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	runtimeDir := filepath.Join(root, "runtime")
	stateDir := filepath.Join(root, "state")
	sessionDir := filepath.Join(root, "xdg")
	for _, d := range []string{runtimeDir, stateDir, sessionDir} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.Open(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	account := access.New(store, security.Crypto{}, time.Now, uid, "activation", store)
	srv, err := ipc.ListenAccess(runtimeDir, uid, account, foundation.Status{Instance: "mcp-atlas"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	attachMCPAtlasHooks(srv, store)
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(runCtx) }()
	t.Cleanup(func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	seedMCPAtlasCompany(t, ctx, runtimeDir, sessionDir, filepath.Join(root, "client"), uid)
	return root, runtimeDir, sessionDir
}

func attachMCPAtlasHooks(srv *ipc.Server, store *storage.Store) {
	ipc.AttachInspect(srv, ipc.InspectHooks{
		DBStats: store.InspectDBStats,
		AccountName: func(ctx context.Context) string {
			st, code := store.Read(ctx)
			if code == access.OK && st.Account != nil {
				return st.Account.Name
			}
			return ""
		},
		ActiveCompany: func(ctx context.Context) (string, string) {
			st, code := store.Read(ctx)
			if code == access.OK && st.Account != nil {
				return st.Account.Profile, "Empresa Teste"
			}
			return "", ""
		},
		AtlasPreview: func(context.Context, string) (*ipc.InspectAtlasPreview, equipment.Code) {
			p, err := ipc.BuildAtlasPreview(time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC), atlassync.SourceData{
				ConcentratorSessions: []atlassync.ConcentratorSessionBatch{{
					ConcentratorID: "dev_1", ObservedAt: "2026-12-02T14:59:00Z",
					Rows: []equipment.PPRow{{Login: "login.sigiloso", State: "ONLINE"}},
				}},
				RadioLinks: []equipment.RadioLink{{
					Concentrator: "dev_1", Login: "login.sigiloso", AP: "ap_1", MAC: "02:00:00:00:00:01",
				}},
			})
			if err != nil {
				return nil, equipment.Unavailable
			}
			return p, equipment.OK
		},
	})
}

func seedMCPAtlasCompany(t *testing.T, ctx context.Context, runtimeDir, sessionDir, clientDir string, uid uint32) {
	t.Helper()
	ui := ipc.NewAccountClient(runtimeDir, clientDir, uid)
	if r := ui.Call(ctx, ipc.Request{Op: "access.register", Name: "tech", Password: "atlas-mcp-password"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	if r := ui.Call(ctx, ipc.Request{Op: "access.login", Name: "tech", Password: "atlas-mcp-password"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	created := ui.Call(ctx, ipc.Request{Op: "company.create", Name: "Empresa Teste"})
	if created.Code != foundation.OK || len(created.Data.Companies) == 0 {
		t.Fatal(created.Code)
	}
	if r := ui.Call(ctx, ipc.Request{Op: "company.select", Name: created.Data.Companies[0].ID}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	client := ipc.NewInspectClient(runtimeDir, sessionDir, "", uid)
	if code := client.Login(ctx, "atlas-mcp-password"); code != foundation.OK {
		t.Fatal(code)
	}
}
