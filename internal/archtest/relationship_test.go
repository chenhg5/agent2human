package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Relationship inference belongs to the caller's model. Keep the code that
// stores and counts relationship records free of language-specific literals
// and semantic regexes. Prompt prose lives in the i18n catalog.
func TestRelationshipCoreHasNoLanguageWordlists(t *testing.T) {
	files := []string{
		"internal/app/relationship.go", "internal/app/relationship_read.go", "internal/app/relationship_prompt.go", "internal/app/relationship_due.go",
		"internal/app/inbound.go", "internal/domain/relationship.go", "internal/resolve/relationship.go",
		"internal/adapter/sqlite/relationship.go",
	}
	for _, file := range files {
		path := filepath.Join("../..", file)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					break
				}
				v, err := strconv.Unquote(x.Value)
				if err != nil {
					t.Errorf("%s: invalid string: %v", file, err)
					break
				}
				for _, r := range v {
					if r > 127 {
						t.Errorf("%s: non-ASCII string literal at %s; move prompt text to i18n", file, fset.Position(x.Pos()))
						break
					}
				}
			case *ast.CallExpr:
				sel, ok := x.Fun.(*ast.SelectorExpr)
				if !ok {
					break
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					break
				}
				if pkg.Name == "strings" && (sel.Sel.Name == "Contains" || sel.Sel.Name == "EqualFold") {
					t.Errorf("%s: semantic string matching at %s", file, fset.Position(x.Pos()))
				}
				if pkg.Name == "regexp" {
					if len(x.Args) != 1 {
						t.Errorf("%s: regex call at %s", file, fset.Position(x.Pos()))
						break
					}
					lit, ok := x.Args[0].(*ast.BasicLit)
					if !ok {
						t.Errorf("%s: dynamic regex at %s", file, fset.Position(x.Pos()))
						break
					}
					pattern, _ := strconv.Unquote(lit.Value)
					if file != "internal/app/relationship.go" || !strings.HasSuffix(sel.Sel.Name, "Compile") || pattern != `^[a-z][a-z0-9_]*$` {
						t.Errorf("%s: semantic regex at %s", file, fset.Position(x.Pos()))
					}
				}
			}
			return true
		})
	}
}
