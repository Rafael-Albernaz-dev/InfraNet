// Command architecture checks project dependency closure; standard-library internals are leaves.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type pkg struct {
	ImportPath, Name                   string
	Imports, TestImports, XTestImports []string
	Standard                           bool
}
type graph map[string][]string

var neutral = map[string]bool{"context": true, "net/netip": true, "sync": true, "sync/atomic": true, "time": true, "unicode": true, "unicode/utf8": true, "strings": true, "errors": true, "fmt": true, "math": true, "sort": true, "strconv": true, "testing": true, "reflect": true}

// Pure stdlib helpers explicitly authorized for unit/acceptance tests in internal/modules/.
var neutralTest = map[string]bool{"slices": true, "crypto/sha256": true, "encoding/hex": true, "encoding/json": true}

func violation(g graph, start string) string {
	return violationWith(g, start, neutral)
}

func violationWith(g graph, start string, allowed map[string]bool) string {
	var walk func(string, []string, map[string]bool) string
	walk = func(n string, path []string, seen map[string]bool) string {
		if seen[n] {
			return ""
		}
		seen[n] = true
		path = append(path, n)
		if !strings.HasPrefix(n, "infradesktop/") {
			if !allowed[n] {
				return strings.Join(path, " -> ")
			}
			return ""
		}
		if strings.Contains(n, "/adapters/") || strings.Contains(n, "/composition") {
			return strings.Join(path, " -> ")
		}
		for _, to := range g[n] {
			if v := walk(to, path, seen); v != "" {
				return v
			}
		}
		return ""
	}
	return walk(start, nil, map[string]bool{})
}
func checkGuardFixtures() {
	fixtures := []struct {
		name string
		g    graph
		bad  bool
	}{
		{"direct os", graph{"infradesktop/internal/modules/x": {"os"}}, true},
		{"transitive helper net", graph{
			"infradesktop/internal/modules/x": {"infradesktop/internal/helper"},
			"infradesktop/internal/helper":    {"net"},
		}, true},
		{"transitive Wails", graph{
			"infradesktop/internal/modules/x": {"infradesktop/internal/helper"},
			"infradesktop/internal/helper":    {"github.com/wailsapp/wails/v3"},
		}, true},
		{"test import adapter", graph{"infradesktop/internal/modules/x": {"infradesktop/internal/adapters/ipc"}}, true},
		{"neutral helper", graph{
			"infradesktop/internal/modules/x": {"infradesktop/internal/helper"},
			"infradesktop/internal/helper":    {"context", "time"},
		}, false},
	}
	for _, f := range fixtures {
		v := violation(f.g, "infradesktop/internal/modules/x")
		if (v != "") != f.bad {
			panic("guard fixture failed: " + f.name)
		}
		fmt.Println("guard fixture:", f.name, "rejected=", v != "")
	}
}

func discoverPackageDirs() []string {
	// Evidence under docs is historical data, not a product package. Discover
	// authored package directories before go list so broken historical copies
	// cannot prevent checking the complete product dependency closure.
	packageDirs := map[string]bool{}
	err := filepath.WalkDir(".", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != "." && (path == "docs" || name == "vendor" || name == "testdata" || name == "node_modules" ||
				strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
		} else if strings.HasSuffix(entry.Name(), ".go") {
			dir := filepath.Dir(path)
			if dir != "." {
				dir = "./" + filepath.ToSlash(dir)
			}
			packageDirs[dir] = true
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	patterns := make([]string, 0, len(packageDirs))
	for dir := range packageDirs {
		patterns = append(patterns, dir)
	}
	sort.Strings(patterns)
	return patterns
}

func loadPackages(patterns []string) ([]pkg, graph, graph) {
	args := append([]string{"list", "-tags", "gtk3", "-deps", "-test", "-json"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	b, e := cmd.Output()
	if e != nil {
		panic(e)
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	g := graph{}
	prod := graph{}
	var packages []pkg
	for {
		var p pkg
		e = d.Decode(&p)
		if e == io.EOF {
			break
		}
		if e != nil {
			panic(e)
		}
		packages = append(packages, p)
		prod[p.ImportPath] = append([]string(nil), p.Imports...)
		g[p.ImportPath] = append(append(p.Imports, p.TestImports...), p.XTestImports...)
	}
	return packages, g, prod
}

func testAllowedImports() map[string]bool {
	out := make(map[string]bool, len(neutral)+len(neutralTest))
	for k, v := range neutral {
		out[k] = v
	}
	for k, v := range neutralTest {
		out[k] = v
	}
	return out
}

func main() {
	checkGuardFixtures()
	packages, g, prod := loadPackages(discoverPackageDirs())
	testAllowed := testAllowedImports()
	bad := false
	for _, p := range packages {
		// Go-generated test main imports os; authored test imports remain in the checked graph.
		if p.Name == "main" && strings.HasSuffix(p.ImportPath, ".test") {
			continue
		}
		if !strings.HasPrefix(p.ImportPath, "infradesktop/") {
			continue
		}
		if strings.Contains(p.ImportPath, "/modules/") {
			if !strings.Contains(p.ImportPath, " [") {
				if v := violationWith(prod, p.ImportPath, neutral); v != "" {
					fmt.Fprintln(os.Stderr, "ARQ-001 violation:", v)
					bad = true
				}
			}
			if v := violationWith(g, p.ImportPath, testAllowed); v != "" {
				fmt.Fprintln(os.Stderr, "ARQ-001 violation:", v)
				bad = true
			}
		}
		if strings.Contains(p.ImportPath, "/adapters/") {
			for _, to := range p.Imports {
				if strings.Contains(to, "/composition") || to == "infradesktop" {
					fmt.Fprintln(os.Stderr, "composition points outward:", p.ImportPath, to)
					bad = true
				}
			}
		}
		if !strings.Contains(p.ImportPath, " [") {
			fmt.Printf("%s -> %s\n", p.ImportPath, strings.Join(g[p.ImportPath], ", "))
		}
	}
	if bad {
		os.Exit(1)
	}
	fmt.Println("ARQ-001 Go direct/transitive graph: PASS")
}
