package archtest

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/chenhg5/agent2human"

type pkg struct {
	ImportPath string
	Imports    []string // direct, non-test
	Deps       []string // transitive project packages, non-test
}

// listPackages parses the import blocks of every non-test .go file in the
// module and computes each package's transitive project dependencies.
// Reading the files (rather than running go list) keeps go test's cache
// correct: editing an import re-runs this test.
func listPackages(t *testing.T) []pkg {
	t.Helper()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	imports := map[string]map[string]bool{}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if name := d.Name(); file != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "bin" || name == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, file, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		dir, _ := filepath.Rel(root, filepath.Dir(file))
		ip := module
		if dir != "." {
			ip += "/" + filepath.ToSlash(dir)
		}
		if imports[ip] == nil {
			imports[ip] = map[string]bool{}
		}
		for _, spec := range f.Imports {
			v, _ := strconv.Unquote(spec.Path.Value)
			imports[ip][v] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var pkgs []pkg
	for ip, direct := range imports {
		p := pkg{ImportPath: ip}
		for imp := range direct {
			p.Imports = append(p.Imports, imp)
		}
		seen := map[string]bool{}
		var walk func(string)
		walk = func(from string) {
			for imp := range imports[from] {
				if _, local := imports[imp]; local && !seen[imp] {
					seen[imp] = true
					walk(imp)
				}
			}
		}
		walk(ip)
		for d := range seen {
			p.Deps = append(p.Deps, d)
		}
		sort.Strings(p.Deps)
		pkgs = append(pkgs, p)
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].ImportPath < pkgs[j].ImportPath })
	if len(pkgs) < 5 {
		t.Fatalf("found only %d packages under %s; is the test running from internal/archtest?", len(pkgs), root)
	}
	return pkgs
}

// rel strips the module prefix: "internal/app".
func rel(importPath string) string {
	return strings.TrimPrefix(strings.TrimPrefix(importPath, module), "/")
}

func ours(list []string) []string {
	var out []string
	for _, p := range list {
		if p == module || strings.HasPrefix(p, module+"/") {
			out = append(out, rel(p))
		}
	}
	return out
}

func under(p, prefix string) bool { return p == prefix || strings.HasPrefix(p, prefix+"/") }

// layer names the architectural layer of a package, "" if unknown.
func layer(p string) string {
	switch {
	case under(p, "cmd"):
		return "cmd"
	case p == "internal/domain":
		return "domain"
	case p == "internal/port":
		return "port"
	case strings.HasPrefix(p, "internal/port/") && strings.HasSuffix(p, "test"):
		return "contract"
	case p == "internal/policy", p == "internal/resolve", p == "internal/check", p == "internal/registry", p == "internal/i18n", p == "internal/setup", p == "internal/judge", p == "internal/update":
		return "core"
	case under(p, "internal/adapter"):
		return "adapter"
	case p == "internal/app":
		return "app"
	case p == "internal/cli":
		return "cli"
	case p == "internal/web", p == "skills":
		return "web"
	case p == "internal/archtest":
		return "test"
	case p == "evals/harness":
		return "tool"
	}
	return ""
}

// allowed lists, per layer, the layers its project dependencies may be in
// (transitively).
var allowed = map[string][]string{
	"domain":   {},
	"port":     {"domain"},
	"core":     {"domain", "port", "core"},
	"contract": {"domain", "port", "core"},
	"adapter":  {"domain", "port", "core", "adapter", "app"},
	"web":      {},
	"app":      {"domain", "port", "core"},
	"cli":      {"domain", "port", "core", "app"},
	"cmd":      {"domain", "port", "core", "app", "cli", "adapter", "web"},
	"test":     {},
	"tool":     {}, // evals/harness drives the a2h binary; it imports no a2h package
}

// pure packages do no I/O: they may not import these directly.
var pure = map[string]bool{"internal/resolve": true, "internal/check": true, "internal/domain": true, "internal/i18n": true, "internal/setup": true, "internal/judge": true, "internal/update": true}
var ioPackages = []string{"os", "os/exec", "net", "net/http", "database/sql", "io/ioutil", "syscall"}

func TestDependencyDirection(t *testing.T) {
	for _, p := range listPackages(t) {
		name := rel(p.ImportPath)
		l := layer(name)
		if l == "" {
			t.Errorf("%s: not in any layer; add it to archtest.layer and AGENTS.md", name)
			continue
		}
		ok := map[string]bool{}
		for _, a := range allowed[l] {
			ok[a] = true
		}
		for _, dep := range ours(p.Deps) {
			if dl := layer(dep); !ok[dl] {
				t.Errorf("%s (%s) depends on %s (%s); %s may only depend on %v", name, l, dep, dl, l, allowed[l])
			}
		}
		// Only the HTTP adapter can call app use cases. Its project imports
		// are deliberately narrower than its transitive dependency graph.
		for _, imp := range ours(p.Imports) {
			if name == "internal/adapter/httpapi" {
				if imp != "internal/app" && imp != "internal/domain" && imp != "internal/i18n" {
					t.Errorf("%s cannot import %s", name, imp)
				}
			} else if l == "adapter" && imp == "internal/app" {
				t.Errorf("%s cannot import %s", name, imp)
			}
		}
		// Only the composition root and adapters themselves import adapters.
		if l != "cmd" && l != "adapter" {
			for _, imp := range ours(p.Imports) {
				if layer(imp) == "adapter" {
					t.Errorf("%s imports adapter %s; only cmd/a2h wires adapters", name, imp)
				}
			}
		}
		if pure[name] {
			for _, imp := range p.Imports {
				for _, bad := range ioPackages {
					if imp == bad {
						t.Errorf("%s is a pure package but imports %s", name, imp)
					}
				}
			}
		}
	}
}

func TestLayerTable(t *testing.T) {
	// Guard the classifier itself.
	cases := map[string]string{
		"internal/domain": "domain", "internal/port": "port", "internal/port/storetest": "contract",
		"internal/adapter/sqlite": "adapter", "internal/adapter/channel/lark": "adapter",
		"internal/check": "core", "internal/app": "app", "internal/cli": "cli", "cmd/a2h": "cmd",
		"internal/whatever": "",
	}
	for p, want := range cases {
		if got := layer(p); got != want {
			t.Errorf("layer(%s) = %q, want %q", p, got, want)
		}
	}
}
