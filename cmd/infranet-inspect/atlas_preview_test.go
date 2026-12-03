package main

import (
	"bytes"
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

func TestCLIAtlasPreviewSummaryOnlyStdoutAndSecureOutputFile(t *testing.T) {
	ctx := context.Background()
	root, runtimeDir, sessionDir := startAtlasPreviewTestDaemon(t, ctx)
	uid := uint32(os.Getuid())

	var out, errBuf bytes.Buffer
	code := runCLI(ctx, uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir,
		args: []string{"atlas-preview"}, stdout: &out, stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("atlas-preview failed: code=%d err=%s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "login.sigiloso") || strings.Contains(out.String(), "02:00:00:00:00:01") {
		t.Fatalf("stdout must not expose login or MAC: %s", out.String())
	}
	var summary atlassync.PreviewSummary
	if err := json.Unmarshal(out.Bytes(), &summary); err != nil || summary.Sessions != 1 {
		t.Fatalf("expected valid summary JSON, got err=%v body=%s", err, out.String())
	}
	verifyAtlasOutputFile(t, ctx, uid, atlasPreviewOutputRoot(t, root), runtimeDir, sessionDir)
}

func atlasPreviewOutputRoot(t *testing.T, root string) string {
	t.Helper()
	inside, err := pathInsideGitRepo(filepath.Join(root, "preview.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !inside {
		return root
	}
	// Go's temporary root may itself sit below a .git marker supplied by
	// the test runner. Exercise the allowed case on a separate Linux temp root.
	root, err = os.MkdirTemp("/var/tmp", "infranet-atlas-preview-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	return root
}

func verifyAtlasOutputFile(t *testing.T, ctx context.Context, uid uint32, root, runtimeDir, sessionDir string) {
	t.Helper()
	outFile := filepath.Join(root, "preview.json")
	var out, errBuf bytes.Buffer
	code := runCLI(ctx, uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir, smokeOutput: outFile,
		args: []string{"atlas-preview"}, stdout: &out, stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("atlas-preview --output failed: code=%d err=%s", code, errBuf.String())
	}
	info, err := os.Stat(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}
	fileBody, err := os.ReadFile(outFile)
	if err != nil || !strings.Contains(string(fileBody), "login.sigiloso") {
		t.Fatalf("expected full JSON in --output file, err=%v", err)
	}
	gitRepo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(gitRepo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	code = runCLI(ctx, uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir, smokeOutput: filepath.Join(gitRepo, "inside.json"),
		args: []string{"atlas-preview"}, stdout: &out, stderr: &errBuf,
	})
	if code == 0 {
		t.Fatal("expected --output inside git repo to be rejected")
	}
}

func startAtlasPreviewTestDaemon(t *testing.T, ctx context.Context) (string, string, string) {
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
	srv, err := ipc.ListenAccess(runtimeDir, uid, account, foundation.Status{Instance: "cli-atlas"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	attachCLIAtlasHooks(srv, store)
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(runCtx) }()
	t.Cleanup(func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	})
	seedCLIAtlasCompany(t, ctx, runtimeDir, sessionDir, filepath.Join(root, "client"), uid)
	return root, runtimeDir, sessionDir
}

func attachCLIAtlasHooks(srv *ipc.Server, store *storage.Store) {
	ipc.AttachInspect(srv, ipc.InspectHooks{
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

func seedCLIAtlasCompany(t *testing.T, ctx context.Context, runtimeDir, sessionDir, clientDir string, uid uint32) {
	t.Helper()
	ui := ipc.NewAccountClient(runtimeDir, clientDir, uid)
	if r := ui.Call(ctx, ipc.Request{Op: "access.register", Name: "tech", Password: "atlas-cli-password"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}
	if r := ui.Call(ctx, ipc.Request{Op: "access.login", Name: "tech", Password: "atlas-cli-password"}); r.Code != foundation.OK {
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
	if code := client.Login(ctx, "atlas-cli-password"); code != foundation.OK {
		t.Fatal(code)
	}
}
