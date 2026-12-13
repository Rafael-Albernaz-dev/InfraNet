package golden_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"infradesktop/internal/adapters/routerssh/radioparse"
	"infradesktop/internal/testsupport/golden"
)

func TestInspectorProjectionKeepsPrivateValuesOutOfGoldenCorpus(t *testing.T) {
	root := repoRoot(t)
	const injected = "\n local-ipv6-address=2001:db8:bad::ca ipsrc=203.0.113.233 " +
		"name=unique-fixture-login mac-address=EE:14:78:63:29:41 comment=\"unique-fixture-name\""
	for _, entry := range golden.Manifest {
		t.Run(entry.Path, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, entry.Path))
			if err != nil {
				t.Fatal(err)
			}
			raw := string(data) + injected
			projected := []string{radioparse.AnonymizeInspectProbe("", raw), radioparse.AnonymizeInventoryProbe(raw, "system-resource")}
			for _, name := range []string{"ap-complete", "status", "wom", "wstalist"} {
				projected = append(projected, radioparse.AnonymizeInspectProbe(name, raw))
			}
			projected = append(projected, radioparse.AnonymizeInspectProbe("wstalist", string(data)))
			for _, output := range projected {
				assertInspectGoldenProjection(t, entry.Path, output)
			}
		})
	}
	t.Logf("checked projections against %d golden files", len(golden.Manifest))
}

func assertInspectGoldenProjection(t *testing.T, path, output string) {
	t.Helper()
	if err := checkIPv4Invariant(path, output); err != nil {
		t.Error(err)
	}
	if err := checkMACInvariant(path, output); err != nil {
		t.Error(err)
	}
	if err := checkSecretInvariant(path, output); err != nil {
		t.Error(err)
	}
	for _, value := range []string{"2001:db8:bad::ca", "203.0.113.233", "EE:14:78:63:29:41", "unique-fixture-"} {
		if strings.Contains(output, value) {
			t.Error("projection exposed a private fixture value")
		}
	}
}
