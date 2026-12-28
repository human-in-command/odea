package internal_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func postgresDiscardedErrors(filePath string, src []byte) ([]int, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, filePath, src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", filePath, err)
	}
	var lines []int
	ast.Inspect(file, func(node ast.Node) bool {
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			if stmt.Tok != token.ASSIGN || len(stmt.Rhs) != 1 || !isDiscardedWriteCall(stmt.Rhs[0]) {
				return true
			}
			if len(stmt.Lhs) > 0 && isIdent(stmt.Lhs[len(stmt.Lhs)-1], "_") {
				lines = append(lines, fileSet.Position(stmt.Pos()).Line)
			}
		case *ast.ExprStmt:
			if isDiscardedWriteCall(stmt.X) {
				lines = append(lines, fileSet.Position(stmt.Pos()).Line)
			}
		}
		return true
	})
	sort.Ints(lines)
	return lines, nil
}

func isDiscardedWriteCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	if sel.Sel.Name == "Exec" {
		return true
	}
	if sel.Sel.Name != "Scan" {
		return false
	}
	inner, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	innerSel, ok := inner.Fun.(*ast.SelectorExpr)
	return ok && innerSel.Sel.Name == "QueryRow"
}

func checkPostgresDiscardedErrors(root string) []string {
	postgresDir := filepath.Join(root, "server", "internal", "adapters", "postgres")
	info, err := os.Stat(postgresDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []string{fmt.Sprintf("stat %s: %v", postgresDir, err)}
	}
	if !info.IsDir() {
		return nil
	}

	const guide = "AGENT_GUIDES/server.md"
	var failures []string
	walkErr := filepath.WalkDir(postgresDir, func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, filePath)
		if err != nil {
			return fmt.Errorf("relative path for %s: %w", filePath, err)
		}
		relative := filepath.ToSlash(rel)
		src, err := os.ReadFile(filePath)
		if err != nil {
			failures = append(failures, fmt.Sprintf("read %s: %v", relative, err))
			return nil
		}
		lines, err := postgresDiscardedErrors(relative, src)
		if err != nil {
			failures = append(failures, err.Error())
			return nil
		}
		for _, line := range lines {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("%s:%d: discarded Exec/QueryRow error", relative, line),
				"ignoring Exec or QueryRow errors hides failed database writes and reads",
				"return the wrapped error to the caller instead of assigning it to _",
				guide,
			))
		}
		return nil
	})
	if walkErr != nil {
		failures = append(failures, fmt.Sprintf("walk %s: %v", postgresDir, walkErr))
	}
	sort.Strings(failures)
	return failures
}

func TestPostgresAdapterNoDiscardedErrors(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatalf("repository root: %v", err)
	}
	if failures := checkPostgresDiscardedErrors(root); len(failures) > 0 {
		t.Fatalf("postgres discarded-error guard failed:\n%s", strings.Join(failures, "\n"))
	}
}

func TestPostgresDiscardedErrorGuard(t *testing.T) {
	t.Parallel()
	t.Run("discarded Exec and QueryRow fail", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeSource(t, root, "server/internal/adapters/postgres/repo.go",
			"package postgres\nfunc f() {\n\t_, _ = q.Exec(ctx, \"DELETE\")\n\t_ = q.QueryRow(ctx, \"SELECT 1\").Scan(&v)\n}\n")
		failures := checkPostgresDiscardedErrors(root)
		if len(failures) != 2 {
			t.Fatalf("expected 2 failures, got %d: %v", len(failures), failures)
		}
	})
	t.Run("handled Exec and QueryRow pass", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeSource(t, root, "server/internal/adapters/postgres/repo.go",
			"package postgres\nfunc f() error {\n\tif _, err := q.Exec(ctx, \"DELETE\"); err != nil { return err }\n\treturn q.QueryRow(ctx, \"SELECT 1\").Scan(&v)\n}\n")
		if failures := checkPostgresDiscardedErrors(root); len(failures) != 0 {
			t.Fatalf("expected 0 failures, got %v", failures)
		}
	})
}
