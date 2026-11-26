package golden_test

import (
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"infradesktop/internal/testsupport/golden"
)

var (
	allowedIPv4Prefixes = []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
	}
	factoryDefaultIPv4s = map[string]map[string]bool{
		"internal/adapters/routerssh/radioparse/testdata/l07_airos_xm_real.txt": {
			"192.168.2.1": true,
		},
	}
	allowedSecretCanaries = map[string]bool{
		"fixture-community-canary": true,
		"local-fixture-only":       true,
		"fixture-secret":           true,
		"[omitido]":                true,
		"none":                     true,
		"false":                    true,
		"true":                     true,
		"":                         true,
	}
	ipv4Pattern   = regexp.MustCompile(`(?:^|[^0-9.])((?:[0-9]{1,3}\.){3}[0-9]{1,3})(?:[^0-9.]|$)`)
	macPattern    = regexp.MustCompile(`(?i)\b([0-9a-f]{2}(?:[:-][0-9a-f]{2}){5})\b`)
	secretPattern = regexp.MustCompile(`(?im)\b(?:trap-)?(?:secret|password|community)\s*[:=]\s*([^\s,;"]+)`)
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("unable to locate caller path")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func discoverTestdataFiles(t *testing.T, root string) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.Contains(rel, "/testdata/") {
			found[rel] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func checkIPv4Invariant(relPath, content string) error {
	for _, match := range ipv4Pattern.FindAllStringSubmatch(content, -1) {
		addr, err := netip.ParseAddr(match[1])
		if err != nil || !addr.Is4() {
			continue
		}
		if isAllowedIPv4(relPath, addr) {
			continue
		}
		return fmt.Errorf("%s contains disallowed IPv4 %s", relPath, addr)
	}
	return nil
}

func isAllowedIPv4(relPath string, addr netip.Addr) bool {
	for _, prefix := range allowedIPv4Prefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return factoryDefaultIPv4s[relPath][addr.String()]
}

func checkMACInvariant(relPath, content string) error {
	for _, match := range macPattern.FindAllStringSubmatch(content, -1) {
		normalized := strings.ToUpper(strings.ReplaceAll(match[1], "-", ":"))
		if isAllowedMAC(normalized) {
			continue
		}
		return fmt.Errorf("%s contains non-local MAC %s", relPath, match[1])
	}
	return nil
}

func isAllowedMAC(normalized string) bool {
	if strings.HasPrefix(normalized, "AA:BB:CC:DD:EE:") {
		return true
	}
	firstByte, err := strconv.ParseUint(normalized[:2], 16, 8)
	if err != nil {
		return false
	}
	return firstByte&0x02 != 0 && firstByte&0x01 == 0
}

func checkSecretInvariant(relPath, content string) error {
	for _, match := range secretPattern.FindAllStringSubmatch(content, -1) {
		value := strings.TrimSpace(match[1])
		if allowedSecretCanaries[strings.ToLower(value)] {
			continue
		}
		return fmt.Errorf("%s contains non-canary secret value %q in %q", relPath, value, strings.TrimSpace(match[0]))
	}
	return nil
}

func validateManifestEntry(t *testing.T, root string, discovered, seen map[string]bool, entry golden.Entry) {
	t.Helper()
	if entry.Path == "" || entry.Family == "" || entry.Version == "" || entry.Command == "" || entry.Parser == "" {
		t.Fatalf("incomplete manifest entry: %+v", entry)
	}
	if seen[entry.Path] {
		t.Fatalf("duplicate manifest entry: %s", entry.Path)
	}
	seen[entry.Path] = true
	if !discovered[entry.Path] {
		t.Fatalf("manifest entry missing on disk: %s", entry.Path)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(entry.Path)))
	if err != nil {
		t.Fatalf("read %s: %v", entry.Path, err)
	}
	text := string(raw)
	for _, checkErr := range []error{
		checkIPv4Invariant(entry.Path, text),
		checkMACInvariant(entry.Path, text),
		checkSecretInvariant(entry.Path, text),
		golden.Parse(entry, raw),
	} {
		if checkErr != nil {
			t.Errorf("%s: %v", entry.Path, checkErr)
		}
	}
}

func TestGoldenCorpusManifestAndInvariants(t *testing.T) {
	root := repoRoot(t)
	discovered := discoverTestdataFiles(t, root)
	seen := map[string]bool{}

	for _, entry := range golden.Manifest {
		validateManifestEntry(t, root, discovered, seen, entry)
	}
	for path := range discovered {
		if !seen[path] {
			t.Errorf("testdata file missing from manifest: %s", path)
		}
	}
}

func TestGoldenInvariantGuardsRejectViolations(t *testing.T) {
	if err := checkIPv4Invariant("any.txt", "address=10.20.30.40"); err == nil {
		t.Fatal("disallowed private IPv4 was accepted")
	}
	if err := checkIPv4Invariant("any.txt", "address=192.168.2.1"); err == nil {
		t.Fatal("factory default IPv4 was accepted outside allowlisted file")
	}
	if err := checkMACInvariant("any.txt", "mac=DC:2C:6E:00:00:01"); err == nil {
		t.Fatal("globally administered MAC was accepted")
	}
	if err := checkMACInvariant("any.txt", "mac=AA:BB:CC:DD:EE:01"); err != nil {
		t.Fatalf("fixture AA:BB:CC:DD:EE:01 MAC rejected: %v", err)
	}
	if err := checkSecretInvariant("any.txt", "trap-community: prod-snmp-secret"); err == nil {
		t.Fatal("non-canary SNMP community was accepted")
	}
	if err := checkSecretInvariant("any.txt", "password=real-router-pass"); err == nil {
		t.Fatal("non-canary password was accepted")
	}
}
