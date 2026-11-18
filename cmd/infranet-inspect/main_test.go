package main

import (
	"bytes"
	"context"
	"encoding/json"
	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/adapters/security"
	"infradesktop/internal/adapters/storage"
	"infradesktop/internal/modules/access"
	"infradesktop/internal/modules/foundation"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCLIGuardrailsAndCommands(t *testing.T) {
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
	srv, err := ipc.ListenAccess(runtimeDir, uid, account, foundation.Status{Instance: "cli-test"}, store.Close)
	if err != nil {
		t.Fatal(err)
	}
	ipc.AttachInspect(srv, ipc.InspectHooks{
		AccountName: func(ctx context.Context) string {
			st, c := store.Read(ctx)
			if c == access.OK && st.Account != nil {
				return st.Account.Name
			}
			return ""
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if e := <-done; e != nil {
			t.Error(e)
		}
	})

	ui := ipc.NewAccountClient(runtimeDir, filepath.Join(root, "client"), uid)
	if r := ui.Call(ctx, ipc.Request{Op: "access.register", Name: "tech", Password: "cli-secret-password"}); r.Code != foundation.OK {
		t.Fatal(r.Code)
	}

	verifyCLIForbiddenInputs(t, uid, runtimeDir, sessionDir)
	verifyCLILoginAndStatus(t, ctx, uid, runtimeDir, sessionDir)
}

func verifyCLIForbiddenInputs(t *testing.T, uid uint32, runtimeDir, sessionDir string) {
	t.Helper()
	if _, err := parseCLIArgs([]string{"login", "--password=secret"}); err == nil {
		t.Fatal("expected --password flag to be rejected")
	}
	var out, errBuf bytes.Buffer
	code := runCLI(context.Background(), uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir,
		args: []string{"login", "extra-password-arg"}, stdout: &out, stderr: &errBuf,
	})
	if code == 0 {
		t.Fatal("expected login with positional password arg to fail")
	}
	out.Reset()
	errBuf.Reset()
	code = runCLI(context.Background(), uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir,
		raw: true, rawAllowed: false, args: []string{"status"}, stdout: &out, stderr: &errBuf,
	})
	if code == 0 || !strings.Contains(errBuf.String(), "--raw") {
		t.Fatalf("expected --raw to fail when stdout is not a terminal: code=%d err=%s", code, errBuf.String())
	}
	verifyGoldenCLIRedirection(t, uid, runtimeDir, sessionDir)
}

func verifyGoldenCLIRedirection(t *testing.T, uid uint32, runtimeDir, sessionDir string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	redirected, err := os.Create(filepath.Join(filepath.Dir(sessionDir), "golden-out.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer redirected.Close()
	opts := cliOptions{
		golden: true, rawAllowed: isCharDevice(redirected), args: []string{"read", "AP", "radio"},
		stdout: redirected, stderr: &errBuf,
	}
	if !validateCLIOptions(opts) {
		t.Fatalf("expected --golden redirection to be accepted: %s", errBuf.String())
	}
	const golden = "radio-name=cliente01 mac-address=02:00:00:00:00:01\n"
	readGolden := func(_ context.Context, target string) (*ipc.InspectGoldenReport, foundation.Code) {
		if target != "AP" {
			t.Fatalf("unexpected AP: %s", target)
		}
		return &ipc.InspectGoldenReport{Golden: golden, Captured: true, Code: string(foundation.OK)}, foundation.OK
	}
	if code := runReadGoldenCmd(context.Background(), readGolden, opts.args[1:], opts); code != 0 {
		t.Fatalf("expected redirected golden output: code=%d err=%s", code, errBuf.String())
	}
	written, err := os.ReadFile(redirected.Name())
	if err != nil || string(written) != golden {
		t.Fatalf("golden file contents = %q, err = %v", written, err)
	}
	errBuf.Reset()
	code := runCLI(context.Background(), uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir,
		golden: true, rawAllowed: true, args: []string{"read", "Conc", "sessions"},
		stdout: &out, stderr: &errBuf,
	})
	if code == 0 || !strings.Contains(errBuf.String(), "--golden") {
		t.Fatalf("expected --golden on non-radio scope to fail: code=%d err=%s", code, errBuf.String())
	}
}

func verifyCLILoginAndStatus(
	t *testing.T, ctx context.Context, uid uint32, runtimeDir, sessionDir string,
) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := runCLI(ctx, uid, cliOptions{
		runtimeDir: runtimeDir,
		sessionDir: sessionDir,
		args:       []string{"login"},
		passwordReader: func() (string, error) {
			return "cli-secret-password", nil
		},
		stdout: &out,
		stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "login OK") {
		t.Fatalf("expected login OK, got code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	code = runCLI(ctx, uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir, jsonOut: true,
		args: []string{"status"}, stdout: &out, stderr: &errBuf,
	})
	if code != 0 {
		t.Fatalf("status --json failed: %s", errBuf.String())
	}
	var st ipc.InspectStatus
	if err := json.Unmarshal(out.Bytes(), &st); err != nil || !st.Authenticated || st.Service != "ready" {
		t.Fatalf("unexpected status JSON: %s (%v)", out.String(), err)
	}
	out.Reset()
	errBuf.Reset()
	code = runCLI(ctx, uid, cliOptions{
		runtimeDir: runtimeDir, sessionDir: sessionDir,
		args: []string{"logout"}, stdout: &out, stderr: &errBuf,
	})
	if code != 0 || !strings.Contains(out.String(), "logout OK") {
		t.Fatalf("logout failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}
