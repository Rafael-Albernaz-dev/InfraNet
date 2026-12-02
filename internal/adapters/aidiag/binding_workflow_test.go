package aidiag_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"infradesktop/internal/adapters/aidiag"
	domaidiag "infradesktop/internal/modules/aidiag"
)

func TestBindingTestStopsAtLoginAndDoesNotCreateLink(t *testing.T) {
	root := t.TempDir()
	fakeBin := t.TempDir()
	writeFakeCLI(t, fakeBin, "claude", `
case "$1" in
  --version) printf 'Claude synthetic version 1\n';;
  auth) printf '{"loggedIn":false,"authMethod":"none"}\n'; exit 1;;
  *) exit 9;;
esac
`)
	t.Setenv("PATH", fakeBin)
	var checks []aidiag.BindingCheck
	_, err := aidiag.TestBinding(t.Context(), aidiag.ProviderBinding{
		Provider: domaidiag.ProviderClaude, Model: "sonnet", Effort: "medium",
	}, "/nonexistent", func(check aidiag.BindingCheck) {
		checks = append(checks, check)
	})
	if err == nil || !strings.Contains(err.Error(), "rode claude") || checks[len(checks)-1].Step != 2 {
		t.Fatalf("expected actionable login failure at step 2, got %v with %+v", err, checks)
	}
	settings, err := aidiag.LoadBindingSettings(root)
	if err != nil || len(settings.Providers) != 0 {
		t.Fatalf("fresh settings must have no links: %+v, %v", settings, err)
	}
}

func TestBindingPreferencesPersistInAnOwnerOnlyFile(t *testing.T) {
	root := t.TempDir()
	binding := aidiag.ProviderBinding{
		Provider: domaidiag.ProviderClaude, Model: "sonnet", Effort: "high",
		TestedAt: time.Now().UTC().Truncate(time.Second), TestMS: 510,
	}
	settings := aidiag.BindingSettings{
		Providers: map[domaidiag.Provider]aidiag.ProviderBinding{binding.Provider: binding},
		Default:   binding.Provider, TimeoutSec: 120,
	}
	if err := aidiag.SaveBindingSettings(root, settings); err != nil {
		t.Fatal(err)
	}
	actual, err := aidiag.LoadBindingSettings(root)
	if err != nil || actual.Default != binding.Provider || actual.Providers[binding.Provider] != binding {
		t.Fatalf("binding did not survive reload: %+v, %v", actual, err)
	}
	info, err := os.Stat(filepath.Join(root, "ai-bindings.json"))
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("binding file must have 0600 permissions: %v, %v", info, err)
	}
}
