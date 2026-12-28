package internal_test

import (
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var accountPauseJSONBPattern = regexp.MustCompile(`#>>|->>?\s*'(?:trial|quota_backoffs)'`)

func accountPauseJSONBAccess(source string) []string {
	return accountPauseJSONBPattern.FindAllString(source, -1)
}

func TestArchitectureNoAccountPauseJSONB(t *testing.T) {
	root := filepath.Join("adapters", "postgres")
	scanned := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		_, files, file, err := readAndParse(path)
		if err != nil {
			return err
		}
		scanned++
		ast.Inspect(file, func(node ast.Node) bool {
			if found := accountPauseJSONBInLiteral(node); len(found) > 0 {
				t.Error(formatArchFailure(
					fmt.Sprintf("%s:%d: JSONB access %q", path, files.Position(node.Pos()).Line, found),
					"trial and quota pause state is typed in tool_account_pauses",
					"query the table, or read the document through tool_account_capabilities()",
					"AGENT_GUIDES/database.md",
				))
			}
			return true
		})
		return nil
	})
	if err != nil || scanned == 0 {
		t.Fatalf("scanned %d files of %s: %v", scanned, root, err)
	}
}

func accountPauseJSONBInLiteral(node ast.Node) []string {
	literal, ok := node.(*ast.BasicLit)
	if !ok || literal.Kind != token.STRING {
		return nil
	}
	text, err := strconv.Unquote(literal.Value)
	if err != nil {
		return nil
	}
	return accountPauseJSONBAccess(text)
}

func TestAccountPauseJSONBDetector(t *testing.T) {
	for source, want := range map[string]bool{
		`WHERE (capabilities #>> $1)::timestamptz <= $2`: true,
		`capabilities->'trial'`:                          true,
		`capabilities -> 'quota_backoffs' -> 'gemini'`:   true,
		`capabilities->>'trial'`:                         true,
		`SELECT capabilities->'models'`:                  false,
		`SELECT trial_until FROM tool_account_pauses`:    false,
		`tool_account_capabilities(id, capabilities)`:    false,
	} {
		if got := len(accountPauseJSONBAccess(source)) > 0; got != want {
			t.Errorf("%q: detected %v, want %v", source, got, want)
		}
	}
}
