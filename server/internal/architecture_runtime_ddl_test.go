package internal_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var postgresRuntimeDDLPattern = regexp.MustCompile(`(?i)\b(?:CREATE|ALTER)\s+TABLE\b`)

const postgresMigrateRelativePath = "server/internal/adapters/postgres/migrate.go"

func checkPostgresRuntimeDDL(root string) []string {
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
		if relative == postgresMigrateRelativePath {
			return nil
		}
		_, fileSet, file, err := readAndParse(filePath)
		if err != nil {
			failures = append(failures, err.Error())
			return nil
		}
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, unquoteErr := strconv.Unquote(lit.Value)
			if unquoteErr != nil {
				return true
			}
			if match := postgresRuntimeDDLPattern.FindString(text); match != "" {
				line := fileSet.Position(lit.Pos()).Line
				stmt := strings.Join(strings.Fields(strings.ToUpper(match)), " ")
				failures = append(failures, formatArchFailure(
					fmt.Sprintf("%s:%d: runtime DDL %q in postgres adapter", relative, line, stmt),
					"schema changes belong in numbered migrations under server/db/migrations/, not in runtime postgres adapters",
					"move the DDL into a new additive migration and remove it from the Go adapter",
					"AGENT_GUIDES/database.md#migrations",
				))
			}
			return true
		})
		return nil
	})
	if walkErr != nil {
		failures = append(failures, fmt.Sprintf("walk %s: %v", postgresDir, walkErr))
	}
	sort.Strings(failures)
	return failures
}

func TestPostgresAdapterNoRuntimeDDL(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatalf("repository root: %v", err)
	}
	if failures := checkPostgresRuntimeDDL(root); len(failures) > 0 {
		t.Fatalf("postgres runtime DDL guard failed:\n%s", strings.Join(failures, "\n"))
	}
}

func TestRuntimeDDLGuard(t *testing.T) {
	t.Parallel()
	t.Run("create table in adapter fails", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeSource(t, root, "server/internal/adapters/postgres/ui_operations_repo.go",
			"package postgres\nconst q = `CREATE TABLE IF NOT EXISTS reconnect_streams (id TEXT)`\n")
		expectFailure(t, checkPostgresRuntimeDDL(root), `runtime DDL "CREATE TABLE"`)
	})
	t.Run("multiline lowercase alter table in adapter fails", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeSource(t, root, "server/internal/adapters/postgres/repo.go",
			"package postgres\nconst q = \"alter\\n\\ttable reconnect_streams add column x int\"\n")
		expectFailure(t, checkPostgresRuntimeDDL(root), `runtime DDL "ALTER TABLE"`)
	})
	t.Run("migrate.go and test files and comments pass", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeSource(t, root, "server/internal/adapters/postgres/migrate.go",
			"package postgres\nconst q = `CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT)`\n")
		writeSource(t, root, "server/internal/adapters/postgres/migration_test.go",
			"package postgres_test\nconst q = `ALTER TABLE reconnect_streams ADD COLUMN x INT`\n")
		writeSource(t, root, "server/internal/adapters/postgres/repo.go",
			"package postgres\n// CREATE TABLE and ALTER TABLE in comments are ignored.\nconst q = `SELECT id FROM reconnect_streams`\n")
		expectPass(t, checkPostgresRuntimeDDL(root))
	})
}
