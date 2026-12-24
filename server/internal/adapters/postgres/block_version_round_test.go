package postgres_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var blockVersionColumns = regexp.MustCompile(`INSERT INTO block_versions\s*\(([^)]*)\)`)

func TestEveryBlockVersionNamesItsRound(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("list sources: %v", err)
	}
	round := regexp.MustCompile(`\bround\b`)
	writes := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		for _, m := range blockVersionColumns.FindAllSubmatch(src, -1) {
			writes++
			if !round.Match(m[1]) {
				t.Errorf("%s writes a block version without its round: (%s)", f, m[1])
			}
		}
	}
	if writes == 0 {
		t.Fatal("no write of a block version found: the pattern no longer matches")
	}
}
