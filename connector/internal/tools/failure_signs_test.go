package tools_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// failureWords: the words of a refused, unreachable or unknown-model failure.
var failureWords = regexp.MustCompile(`(?i)rate[-_ ]?limit|usage limit|hit your limit|weekly limit|monthly limit|` +
	`spending limit|quota|out of credit|insufficient|credit balance|too many requests|resource_exhausted|` +
	`\b(http|status|code|error):? (429|50[23])\b|service unavailable|bad gateway|overloaded|upstream|` +
	`cannot use this model|/login`)

// TestNoFailureTextLeftInAdapters: an adapter reads contract's table of signs.
// It neither matches a message against such words itself nor lists them.
func TestNoFailureTextLeftInAdapters(t *testing.T) {
	matchers := map[string]bool{"Contains": true, "HasPrefix": true, "HasSuffix": true, "Index": true,
		"EqualFold": true, "MustCompile": true}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			var listed []ast.Expr
			switch n := n.(type) {
			case *ast.CallExpr:
				if f, ok := n.Fun.(*ast.SelectorExpr); ok && matchers[f.Sel.Name] {
					listed = n.Args
				}
			case *ast.CompositeLit:
				if a, ok := n.Type.(*ast.ArrayType); ok {
					if e, ok := a.Elt.(*ast.Ident); ok && e.Name == "string" {
						listed = n.Elts
					}
				}
			}
			for _, e := range listed {
				lit, ok := e.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				if s, err := strconv.Unquote(lit.Value); err == nil && failureWords.MatchString(s) {
					t.Errorf("%s: failure text %q: add it to contract/failure_signs.go", set.Position(lit.Pos()), s)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
