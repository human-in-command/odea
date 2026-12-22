package internal_test

import (
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"odea/server/db/migrations"
)

var migrationFileName = regexp.MustCompile(`^(\d{6})_[a-z0-9_]+\.sql$`)

// migrationNumberFailures refuses a migration file whose name is not
// NNNNNN_name.sql and two files sharing one number: migrations apply in file
// name order, so a clash would leave their relative order to the name suffix.
func migrationNumberFailures(fsys fs.FS) []string {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return []string{fmt.Sprintf("read migrations: %v", err)}
	}
	byNumber := map[string][]string{}
	var failures []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".sql") {
			continue
		}
		match := migrationFileName.FindStringSubmatch(name)
		if match == nil {
			failures = append(failures, fmt.Sprintf("%s: migration name must be NNNNNN_name.sql with a six-digit number", name))
			continue
		}
		byNumber[match[1]] = append(byNumber[match[1]], name)
	}
	numbers := make([]string, 0, len(byNumber))
	for number := range byNumber {
		numbers = append(numbers, number)
	}
	sort.Strings(numbers)
	for _, number := range numbers {
		if names := byNumber[number]; len(names) > 1 {
			failures = append(failures, fmt.Sprintf("migration number %s is used by %s: take the next free number", number, strings.Join(names, ", ")))
		}
	}
	return failures
}

func TestMigrationNumbersAreUnique(t *testing.T) {
	t.Parallel()
	if failures := migrationNumberFailures(migrations.FS); len(failures) > 0 {
		t.Fatalf("migration numbering failed:\n%s", strings.Join(failures, "\n"))
	}
}

func TestMigrationNumberFailures(t *testing.T) {
	t.Parallel()
	file := &fstest.MapFile{Data: []byte("SELECT 1;")}
	t.Run("distinct numbers pass", func(t *testing.T) {
		t.Parallel()
		if got := migrationNumberFailures(fstest.MapFS{"000001_a.sql": file, "000002_b.sql": file}); len(got) != 0 {
			t.Fatalf("unexpected failures: %v", got)
		}
	})
	t.Run("duplicate number fails and names both files", func(t *testing.T) {
		t.Parallel()
		got := migrationNumberFailures(fstest.MapFS{"000007_a.sql": file, "000007_b.sql": file, "000008_c.sql": file})
		if len(got) != 1 || !strings.Contains(got[0], "000007_a.sql, 000007_b.sql") {
			t.Fatalf("want one failure naming both files, got %v", got)
		}
	})
	t.Run("name without six-digit number fails", func(t *testing.T) {
		t.Parallel()
		got := migrationNumberFailures(fstest.MapFS{"12_short.sql": file})
		if len(got) != 1 || !strings.Contains(got[0], "six-digit") {
			t.Fatalf("want a naming failure, got %v", got)
		}
	})
}
