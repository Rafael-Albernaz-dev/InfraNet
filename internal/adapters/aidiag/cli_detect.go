package aidiag

import (
	"os"
	"os/exec"
	"path/filepath"

	domaidiag "infradesktop/internal/modules/aidiag"
)

type ProviderStatus struct {
	ID        domaidiag.Provider `json:"id"`
	Name      string             `json:"name"`
	Status    string             `json:"status"`
	Installed bool               `json:"installed"`
	Available bool               `json:"available"`
}

func DetectLocalCLIs(lookPath func(string) (string, error), homeDir func() (string, error)) []ProviderStatus {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if homeDir == nil {
		homeDir = os.UserHomeDir
	}
	home, err := homeDir()
	if err != nil {
		home = ""
	}
	return []ProviderStatus{
		detectOneCLI(domaidiag.ProviderClaude, "Claude Code", "claude", lookPath, hasClaudeLogin(home)),
		detectOneCLI(domaidiag.ProviderCodex, "Codex", "codex", lookPath, hasCodexLogin(home)),
		detectOneCLI(domaidiag.ProviderAgy, "Gemini (agy)", "agy", lookPath, hasAgyLogin(home)),
	}
}

func detectOneCLI(
	id domaidiag.Provider, name, binary string, lookPath func(string) (string, error), loggedIn bool,
) ProviderStatus {
	// ignored: only verifying whether the CLI binary exists in PATH.
	if _, err := lookPath(binary); err != nil {
		return ProviderStatus{
			ID: id, Name: name, Status: "Não encontrada", Available: false,
		}
	}
	if !loggedIn {
		return ProviderStatus{
			ID: id, Name: name, Status: "Instalada, sem login", Installed: true, Available: false,
		}
	}
	return ProviderStatus{
		ID: id, Name: name, Status: "Instalada e com login", Installed: true, Available: true,
	}
}

func hasClaudeLogin(home string) bool {
	if custom := os.Getenv("CLAUDE_CONFIG_DIR"); custom != "" {
		return fileExists(filepath.Join(custom, ".credentials.json"))
	}
	if home == "" {
		return false
	}
	return fileExists(filepath.Join(home, ".claude", ".credentials.json")) ||
		fileExists(filepath.Join(home, ".claude.json"))
}

func hasCodexLogin(home string) bool {
	if custom := os.Getenv("CODEX_HOME"); custom != "" {
		return fileExists(filepath.Join(custom, "auth.json"))
	}
	if home == "" {
		return false
	}
	return fileExists(filepath.Join(home, ".codex", "auth.json"))
}

func hasAgyLogin(home string) bool {
	if home == "" {
		return false
	}
	base := filepath.Join(home, ".gemini", "antigravity-cli")
	return fileExists(filepath.Join(base, "antigravity-oauth-token")) &&
		fileExists(filepath.Join(base, "bin"))
}

func fileExists(path string) bool {
	// ignored: only verifying file/dir existence on disk.
	_, err := os.Stat(path)
	return err == nil
}
