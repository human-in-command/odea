package apiv3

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
)

var sharedLimitConcepts = regexp.MustCompile(`^(?:deckquestionmax|attachmentnamemax|attachmentmaxbytes|messagemaxlen|` +
	`wakeupbodymax|wakeupcommandtextmax|wakeuptimesmax|maxwakeuptimes|maxwakeupbody|` +
	`warmhibernate(?:default|min|max)(?:idle|context|fallback))`)

func TestSharedLimitsAreNotCopied(t *testing.T) {
	t.Parallel()
	copies := findLimitCopies(t, []string{"../../server", "../../connector", "../../shared"})
	if len(copies) != 0 {
		t.Fatalf("a shared limit is written again as a literal (read the apiv3 constant instead):\n  %s",
			strings.Join(copies, "\n  "))
	}
}

func TestSharedLimitCopyGuardFlagsPlantedCopy(t *testing.T) {
	t.Parallel()
	const src = `package x

import "odea/shared/apiv3"

const deckQuestionMax = 120
const okRead = apiv3.DeckQuestionMaxLen
const maxAbandons = 2
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "planted.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := copiesInFile(fset, f)
	if len(got) != 1 || !strings.Contains(got[0], "deckQuestionMax") {
		t.Fatalf("planted copy: got %v, want exactly deckQuestionMax", got)
	}
}

func findLimitCopies(t *testing.T, roots []string) []string {
	t.Helper()
	var out []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "vendor" || (strings.HasPrefix(d.Name(), ".") && path != root) {
					return filepath.SkipDir
				}
				if filepath.ToSlash(path) == "../../shared/apiv3" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			out = append(out, copiesInFile(fset, f)...)
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", root, err)
		}
	}
	return out
}

func copiesInFile(fset *token.FileSet, f *ast.File) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range spec.Names {
			if i >= len(spec.Values) || !sharedLimitConcepts.MatchString(strings.ToLower(name.Name)) {
				continue
			}
			if _, literal := evalIntExpr(spec.Values[i]); !literal {
				continue
			}
			out = append(out, fset.Position(name.Pos()).String()+" "+name.Name)
		}
		return true
	})
	return out
}

func evalIntExpr(expr ast.Expr) (int64, bool) {
	switch node := expr.(type) {
	case *ast.BasicLit:
		if node.Kind != token.INT {
			return 0, false
		}
		value, err := strconv.ParseInt(strings.ReplaceAll(node.Value, "_", ""), 0, 64)
		return value, err == nil
	case *ast.ParenExpr:
		return evalIntExpr(node.X)
	case *ast.CallExpr:
		if len(node.Args) != 1 {
			return 0, false
		}
		return evalIntExpr(node.Args[0])
	case *ast.BinaryExpr:
		left, okA := evalIntExpr(node.X)
		right, okB := evalIntExpr(node.Y)
		if !okA || !okB {
			return 0, false
		}
		switch node.Op {
		case token.MUL:
			return left * right, true
		case token.ADD:
			return left + right, true
		case token.SUB:
			return left - right, true
		case token.SHL:
			return left << uint(right), true
		}
	}
	return 0, false
}
