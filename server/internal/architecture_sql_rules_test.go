package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var sqlRuleForbiddenWords = []string{
	"'@odea'",
	"'demande'",
	"'ouvert'",
	"'ferme'",
	"'archive'",
	"'systeme'",
	"'tout'",
	"'depuis'",
}

var sqlRuleStoredKeys = []string{"->>'depuis'"}

var sqlRuleKeyword = regexp.MustCompile(`(?i)\b(select|insert|update|delete|where|from|join|values|conflict|returning|unnest)\b|\bin\s*\(`)

var pgxAllowedPrefixes = []string{
	"server/internal/adapters/postgres/",
	"server/internal/dbtrace/",
	"server/internal/testhttp/",
	"server/internal/testpg/",
	"server/internal/testserver/",
	"server/cmd/",
}

func sqlRuleViolations(text string) []string {
	if !sqlRuleKeyword.MatchString(text) {
		return nil
	}
	for _, key := range sqlRuleStoredKeys {
		text = strings.ReplaceAll(text, key, "")
	}
	lower := strings.ToLower(text)
	var found []string
	for _, word := range sqlRuleForbiddenWords {
		if strings.Contains(lower, word) {
			found = append(found, word)
		}
	}
	return found
}

func sqlDriverImportForbidden(relative, importPath string) bool {
	if !strings.HasPrefix(relative, "server/") {
		return false
	}
	if importPath != "database/sql" && importPath != "github.com/jackc/pgx" && !strings.HasPrefix(importPath, "github.com/jackc/pgx/") {
		return false
	}
	for _, prefix := range pgxAllowedPrefixes {
		if strings.HasPrefix(relative, prefix) {
			return false
		}
	}
	return true
}

func sqlRuleFindings(relative string, src []byte) ([]string, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, relative, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", relative, err)
	}
	var findings []string
	for _, importPath := range importPaths(file) {
		if sqlDriverImportForbidden(relative, importPath) {
			findings = append(findings, formatArchFailure(
				fmt.Sprintf("%s: imports %s", relative, importPath),
				"a SQL driver is imported only by server/internal/adapters/postgres and the wiring or test helpers",
				"move the query into a function of adapters/postgres and call it from there",
				"AGENT_GUIDES/database.md",
			))
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		lit, ok := node.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		text, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		for _, word := range sqlRuleViolations(text) {
			findings = append(findings, formatArchFailure(
				fmt.Sprintf("%s:%d: SQL writes %s", relative, fileSet.Position(lit.Pos()).Line, word),
				"SQL text never writes a French state word or the human handle suffix; the states are English and Go formats handles",
				"compare with the English state, or format the handle with domain.FormatHumanHandle or domain.FormatAgentHandle in Go",
				"AGENT_GUIDES/database.md",
			))
		}
		return true
	})
	return findings, nil
}

func TestSQLRulesGate(t *testing.T) {
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	files, err := productionFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, relative := range sortedFileNames(files) {
		src, err := os.ReadFile(files[relative])
		if err != nil {
			t.Fatalf("read %s: %v", relative, err)
		}
		findings, err := sqlRuleFindings(relative, src)
		if err != nil {
			t.Fatal(err)
		}
		for _, finding := range findings {
			t.Error(finding)
		}
	}
}

func TestSQLRuleViolations(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []string
	}{
		{"French open state in a filter", "WHERE t.state IN ('open', 'ouvert')", []string{"'ouvert'"}},
		{"French handle suffix in SQL", "SELECT a.name || '@odea' FROM agents a", []string{"'@odea'"}},
		{"French gateway word in SQL", "SELECT CASE WHEN x THEN 'tout' ELSE 'depuis' END", []string{"'tout'", "'depuis'"}},
		{"stored JSON key is kept", "SELECT parameters->>'depuis' FROM actions", nil},
		{"English states are fine", "WHERE t.state IN ('open', 'archived')", nil},
		{"a sentence is not SQL", "Proposal operation must be 'edit' or 'archive'.", nil},
		{"the handle suffix is a Go value", "return name + \"@odea\"", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := sqlRuleViolations(c.text)
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("sqlRuleViolations(%q) = %v, want %v", c.text, got, c.want)
			}
		})
	}
}

func TestSQLDriverImportForbidden(t *testing.T) {
	cases := []struct {
		relative, importPath string
		want                 bool
	}{
		{"server/internal/adapters/postgres/pool.go", "github.com/jackc/pgx/v5", false},
		{"server/internal/app/content/service.go", "github.com/jackc/pgx/v5", true},
		{"server/internal/app/content/service.go", "github.com/jackc/pgx/v5/pgxpool", true},
		{"server/internal/testpg/testpg.go", "github.com/jackc/pgx/v5", false},
		{"server/cmd/odea-migrate/migrator.go", "github.com/jackc/pgx/v5", false},
		{"server/internal/app/content/service.go", "database/sql", true},
		{"server/internal/app/content/service.go", "github.com/jackc/pgx-like/other", false},
		{"connector/internal/tools/zcode/sqlite.go", "database/sql", false},
	}
	for _, c := range cases {
		if got := sqlDriverImportForbidden(c.relative, c.importPath); got != c.want {
			t.Errorf("sqlDriverImportForbidden(%q, %q) = %v, want %v", c.relative, c.importPath, got, c.want)
		}
	}
}

func TestSQLRuleFindingsReportsAForbiddenWordAndAnImport(t *testing.T) {
	src := []byte(`package content

import "github.com/jackc/pgx/v5"

var _ = pgx.ErrNoRows

const q = "SELECT id FROM messages WHERE kind IN ('request', 'demande')"
`)
	findings, err := sqlRuleFindings("server/internal/app/content/bad.go", src)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 2 {
		t.Fatalf("findings = %v, want one import and one SQL word", findings)
	}
	for _, want := range []string{"imports github.com/jackc/pgx/v5", "SQL writes 'demande'"} {
		found := false
		for _, finding := range findings {
			if strings.Contains(finding, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("no finding contains %q in %v", want, findings)
		}
	}
}
