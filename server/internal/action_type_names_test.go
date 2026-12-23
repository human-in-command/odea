package internal_test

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

	"odea/server/internal/domain"
)

var (
	actionsTableRe      = regexp.MustCompile(`(?i)\b(FROM|JOIN|UPDATE|INTO)\s+actions\b`)
	writtenTypeFilterRe = regexp.MustCompile(`(?i)\btype\s*(=|<>|!=|(NOT\s+)?IN\s*\()\s*'`)
)

// writesActionType reports whether a query names an action type in its text
// instead of receiving it as a parameter.
func writesActionType(query string) bool {
	for _, typ := range domain.AllActionTypes() {
		if strings.Contains(query, "'"+typ+"'") {
			return true
		}
	}
	return actionsTableRe.MatchString(query) && writtenTypeFilterRe.MatchString(query)
}

func TestWritesActionType(t *testing.T) {
	t.Parallel()
	for query, want := range map[string]bool{
		"SELECT 1 FROM actions a WHERE a.type IN ('launch')":       true,
		"UPDATE actions SET state = 'x' WHERE type = 'spawn'":      true,
		"AND la.type = 'odea/host.session.spawn'":                  true,
		"AND a.type <> 'permission_wait'":                          true,
		"SELECT 1 FROM actions a WHERE a.type = $1":                false,
		"SELECT 1 FROM deck_blocks b WHERE b.type = 'section'":     false,
		"SELECT 1 FROM handoffs WHERE state IN ('launch', 'done')": false,
	} {
		if got := writesActionType(query); got != want {
			t.Errorf("writesActionType(%q) = %v, want %v", query, got, want)
		}
	}
}

func TestNoActionTypeWrittenInQueries(t *testing.T) {
	t.Parallel()
	fileSet := token.NewFileSet()
	err := filepath.WalkDir("adapters", func(path string, entry fs.DirEntry, err error) error {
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
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(lit.Value)
			if err == nil && writesActionType(text) {
				t.Errorf("%s: action type written in a query; pass it as a parameter", fileSet.Position(lit.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk adapters: %v", err)
	}
}
