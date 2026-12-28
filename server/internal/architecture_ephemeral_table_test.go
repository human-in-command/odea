package internal_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func findPostgresEphemeralTableViolations(postgresDir string) ([]string, error) {
	var violations []string
	err := filepath.WalkDir(postgresDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "ephemeral.go" {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if strings.Contains(line, "ephemeral_") {
				rel, relErr := filepath.Rel(postgresDir, p)
				if relErr != nil {
					rel = p
				}
				violations = append(violations, fmt.Sprintf("%s:%d: references ephemeral_* outside ephemeral.go", filepath.ToSlash(rel), i+1))
			}
		}
		return nil
	})
	return violations, err
}

func TestPostgresEphemeralTablesIsolated(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	postgresDir := filepath.Join(root, "server", "internal", "adapters", "postgres")
	violations, err := findPostgresEphemeralTableViolations(postgresDir)
	if err != nil {
		t.Fatalf("scan postgres adapters: %v", err)
	}
	if len(violations) > 0 {
		t.Fatalf("ephemeral_* tables must only be referenced in ephemeral.go (use PresenceStore/KVStore/RateLimitStore/LockStore ports instead):\n%s",
			strings.Join(violations, "\n"))
	}
}
