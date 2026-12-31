package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var sessionCodeComparison = regexp.MustCompile(`(?is)` +
	`\b(s|ss|ps|sess|se|os|cs|rs|acts|pred|succ|sessions)\.code\b\s*\)?\s*(=|<>|!=|~|\bIN\b|\bI?LIKE\b)` +
	`|(=|<>|!=)\s*(lower\s*\(\s*)?\b(s|ss|ps|sess|se|os|cs|rs|acts|pred|succ|sessions)\.code\b` +
	`|\bFROM\s+sessions\b[^)]*?\bWHERE\b[^)]*?\bcode\b\s*\)?\s*(=|\bIN\b|\bI?LIKE\b)`)

func comparesSessionCode(src []byte) (bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "source.go", src, 0)
	if err != nil {
		return false, err
	}
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true
		}
		if text, err := strconv.Unquote(literal.Value); err == nil && sessionCodeComparison.MatchString(text) {
			found = true
		}
		return true
	})
	return found, nil
}

func TestSessionCodesAreComparedInOnePlace(t *testing.T) {
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	lookup := filepath.Join("adapters", "postgres", "session_code_lookup.go")
	internal := filepath.Join(root, "server", "internal")
	seen := false
	if err := filepath.WalkDir(internal, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		compares, err := comparesSessionCode(src)
		if err != nil {
			return err
		}
		switch {
		case strings.HasSuffix(path, lookup):
			seen = compares
		case compares:
			t.Errorf("%s compares sessions.code: go through %s, which picks the current relay", path, lookup)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Fatalf("%s no longer compares sessions.code: the guard looks at the wrong place", lookup)
	}
}

func TestSessionCodeComparisonDetector(t *testing.T) {
	for source, want := range map[string]bool{
		"package p\nvar q = `WHERE lower(s.code) = lower($1)`":              true,
		"package p\nvar q = `WHERE s.code = ANY($2::text[])`":               true,
		"package p\nvar q = `ON x.ref = s.code`":                            true,
		"package p\nvar q = `SELECT id FROM sessions WHERE code = $1`":      true,
		"package p\nvar q = `SELECT s.code, s.role FROM sessions s`":        false,
		"package p\nvar q = `SELECT COALESCE(s.code, '') FROM sessions s`":  false,
		"package p\nvar q = `UPDATE handoffs SET reason = $1 WHERE id = 1`": false,
	} {
		got, err := comparesSessionCode([]byte(source))
		if err != nil || got != want {
			t.Errorf("comparesSessionCode(%q) = %v, %v, want %v", source, got, err, want)
		}
	}
}
