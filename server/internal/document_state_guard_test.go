package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var documentStateRules = []string{"IsDeckFiledAutomatically", "DeckAnswered"}

var documentStateExceptions = map[string]string{
	"adapters/postgres/content_repo_deck_review.go":      "calls domain.DeckAnswered",
	"adapters/httpapi/content/handlers_content_decks.go": "assigns a document state",
}

var documentStateValues = []string{
	"DeckReaderFiled", "DeckReaderAnswered", "DeckReaderToAnswer", "DeckReaderToRead", "DeckReaderInPreparation",
	"ForYouItemStateNew", "ForYouItemStateModified", "ForYouItemStateFiled", "ForYouItemStateOpen",
}

func domainName(node ast.Expr) string {
	selector, ok := node.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "domain" {
		return ""
	}
	return selector.Sel.Name
}

func buildsDocumentState(node ast.Expr) bool {
	if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
		text, err := strconv.Unquote(literal.Value)
		return err == nil && (text == "filed" || text == "modified")
	}
	return slices.Contains(documentStateValues, domainName(node))
}

func documentStateBreaches(relative string, src []byte) ([]string, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, relative, src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", relative, err)
	}
	var breaches []string
	report := func(node ast.Node, what string) {
		if documentStateExceptions[relative] == what {
			return
		}
		breaches = append(breaches, fmt.Sprintf("%s:%d: %s", relative, fileSet.Position(node.Pos()).Line, what))
	}
	ast.Inspect(file, func(node ast.Node) bool {
		switch found := node.(type) {
		case *ast.CallExpr:
			if name := domainName(found.Fun); slices.Contains(documentStateRules, name) {
				report(found, "calls domain."+name)
			}
		case *ast.CompositeLit:
			if domainName(found.Type) == "DeckReader" && len(found.Elts) > 0 {
				report(found, "builds a domain.DeckReader")
			}
		case *ast.ReturnStmt:
			if slices.ContainsFunc(found.Results, buildsDocumentState) {
				report(found, "returns a document state")
			}
		case *ast.AssignStmt:
			if slices.ContainsFunc(found.Rhs, buildsDocumentState) {
				report(found, "assigns a document state")
			}
		}
		return true
	})
	return breaches, nil
}

func TestNoDocumentStateIsComputedOutsideTheDomain(t *testing.T) {
	t.Parallel()
	var breaches []string
	for _, root := range []string{"app", "adapters"} {
		err := filepath.WalkDir(root, func(filePath string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(filePath, ".go") || strings.HasSuffix(filePath, "_test.go") {
				return err
			}
			src, err := os.ReadFile(filePath)
			if err != nil {
				return err
			}
			found, err := documentStateBreaches(filepath.ToSlash(filePath), src)
			breaches = append(breaches, found...)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(breaches) > 0 {
		t.Errorf("a document state is computed outside domain/:\n%s\nRead domain.DeckReader instead, or extend domain.DeckReaderOf.",
			strings.Join(breaches, "\n"))
	}
}

func TestTheDocumentStateGuardSeesEachWayOfComputingOne(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{
		"a rule called":      `_ = domain.IsDeckFiledAutomatically(a, b, c, now)`,
		"a reader built":     `_ = domain.DeckReader{State: s}`,
		"a state returned":   `return "filed", nil`,
		"a constant written": `state = domain.ForYouItemStateModified`,
	} {
		found, err := documentStateBreaches("adapters/x.go", []byte("package x\nfunc f() {\n"+body+"\n}\n"))
		if err != nil || len(found) != 1 {
			t.Errorf("%s: %v %v", name, found, err)
		}
	}
	found, err := documentStateBreaches("adapters/x.go", []byte("package x\nfunc f() bool {\nreturn r.State == domain.DeckReaderFiled\n}\n"))
	if err != nil || len(found) != 0 {
		t.Errorf("a comparison only reads the state: %v %v", found, err)
	}
}
