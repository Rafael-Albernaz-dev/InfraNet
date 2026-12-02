package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"infradesktop/internal/adapters/ipc"
	"infradesktop/internal/modules/foundation"
)

func runAtlasPreviewCmd(ctx context.Context, client *ipc.InspectClient, args []string, opts cliOptions) int {
	if len(args) != 0 {
		fmt.Fprintln(opts.stderr, "usage: infranet-inspect atlas-preview [--output <arquivo>]")
		return 2
	}
	if opts.smokeOutput != "" {
		inside, err := pathInsideGitRepo(opts.smokeOutput)
		if err != nil {
			fmt.Fprintf(opts.stderr, "invalid --output path: %v\n", err)
			return 2
		}
		if inside {
			fmt.Fprintln(opts.stderr, "--output deve apontar para um caminho fora do repositório Git")
			return 2
		}
	}
	preview, code := client.AtlasPreview(ctx)
	if code != foundation.OK {
		return printError(opts, code, "atlas-preview failed")
	}
	if opts.smokeOutput != "" {
		if err := writeAtlasPreviewOutput(opts.smokeOutput, preview); err != nil {
			fmt.Fprintf(opts.stderr, "failed to write --output: %v\n", err)
			return 1
		}
	}
	return writeJSON(opts.stdout, preview.Summary)
}

func pathInsideGitRepo(path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, err
	}
	dir := filepath.Dir(abs)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for {
		// ignored: only existence of .git is needed to detect a repository root.
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return true, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

func writeAtlasPreviewOutput(path string, preview *ipc.InspectAtlasPreview) error {
	var body any = preview.Payloads
	if len(preview.Payloads) == 1 {
		body = preview.Payloads[0]
	}
	encoded, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// ignored: only the write error is needed when persisting the preview file.
	if _, err = f.Write(encoded); err != nil {
		_ = f.Close() // ignored: write error takes precedence over close error.
		return err
	}
	if err = f.Chmod(0o600); err != nil {
		_ = f.Close() // ignored: chmod error takes precedence over close error.
		return err
	}
	return f.Close()
}
