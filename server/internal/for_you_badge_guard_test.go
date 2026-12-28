package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const (
	forYouBadgeAllowedFile = "adapters/httpapi/ui/handlers_ui_home.go"
	forYouBadgeHelperPkg   = "domain"
	forYouBadgeHelperFunc  = "ForYouBadge"
)

func findForYouBadgeViolations(fileSet *token.FileSet, relPath string, file *ast.File) (allowedCount int, violations []string) {
	isAllowedFile := filepath.ToSlash(relPath) == forYouBadgeAllowedFile

	ast.Inspect(file, func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			for i, lhs := range stmt.Lhs {
				if !isBadgeSelector(lhs) {
					continue
				}
				if isAllowedFile && stmt.Tok == token.ASSIGN && len(stmt.Rhs) == len(stmt.Lhs) && isForYouBadgeCall(stmt.Rhs[i]) {
					allowedCount++
					continue
				}
				pos := fileSet.Position(lhs.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d: Badge modified outside domain.ForYouBadge", pos.Filename, pos.Line))
			}
		case *ast.IncDecStmt:
			if isBadgeSelector(stmt.X) {
				pos := fileSet.Position(stmt.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d: Badge modified with %s", pos.Filename, pos.Line, stmt.Tok))
			}
		case *ast.KeyValueExpr:
			ident, ok := stmt.Key.(*ast.Ident)
			if ok && ident.Name == "Badge" {
				pos := fileSet.Position(stmt.Pos())
				violations = append(violations, fmt.Sprintf("%s:%d: Badge initialized in struct literal; compute it once via domain.ForYouBadge", pos.Filename, pos.Line))
			}
		}
		return true
	})
	return allowedCount, violations
}

func isBadgeSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Badge"
}

func isForYouBadgeCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == forYouBadgeHelperPkg && sel.Sel.Name == forYouBadgeHelperFunc
}

func TestForYouBadgeGuardChecker(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		relPath     string
		src         string
		wantAllowed int
		wantBad     int
	}{
		{
			name:        "allowed single assignment",
			relPath:     forYouBadgeAllowedFile,
			src:         "package ui\nfunc f(p *P) { p.Badge = domain.ForYouBadge(c) }\n",
			wantAllowed: 1,
			wantBad:     0,
		},
		{
			name:        "plus equals rejected",
			relPath:     forYouBadgeAllowedFile,
			src:         "package ui\nfunc f(p *P) { p.Badge += 1 }\n",
			wantAllowed: 0,
			wantBad:     1,
		},
		{
			name:        "minus equals rejected",
			relPath:     "adapters/httpapi/ui/for_you_context.go",
			src:         "package ui\nfunc f(p *P) { p.Badge -= 1 }\n",
			wantAllowed: 0,
			wantBad:     1,
		},
		{
			name:        "increment rejected",
			relPath:     forYouBadgeAllowedFile,
			src:         "package ui\nfunc f(p *P) { p.Badge++ }\n",
			wantAllowed: 0,
			wantBad:     1,
		},
		{
			name:        "struct literal rejected",
			relPath:     "adapters/httpapi/ui/for_you_build.go",
			src:         "package ui\nfunc f() P { return P{Badge: 1} }\n",
			wantAllowed: 0,
			wantBad:     1,
		},
		{
			name:        "assignment in other file rejected",
			relPath:     "adapters/httpapi/ui/for_you_build.go",
			src:         "package ui\nfunc f(p *P) { p.Badge = domain.ForYouBadge(c) }\n",
			wantAllowed: 0,
			wantBad:     1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, tc.relPath, tc.src, 0)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			allowed, bad := findForYouBadgeViolations(fset, tc.relPath, file)
			if allowed != tc.wantAllowed || len(bad) != tc.wantBad {
				t.Fatalf("got allowed=%d bad=%v, want allowed=%d len(bad)=%d", allowed, bad, tc.wantAllowed, tc.wantBad)
			}
		})
	}
}

func TestForYouBadgeComputedOnceInUI(t *testing.T) {
	t.Parallel()
	fileSet := token.NewFileSet()
	totalAllowed := 0
	err := filepath.WalkDir("adapters/httpapi/ui", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			return err
		}
		allowed, violations := findForYouBadgeViolations(fileSet, path, file)
		totalAllowed += allowed
		for _, v := range violations {
			t.Error(v)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk ui: %v", err)
	}
	if totalAllowed != 1 {
		t.Errorf("expected exactly 1 call to domain.ForYouBadge setting Badge in %s, got %d", forYouBadgeAllowedFile, totalAllowed)
	}
}
