package postgres

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var seatEndingSQL = []*regexp.Regexp{
	regexp.MustCompile(`(?is)\bUPDATE\s+sessions\b(?:[^W]|W[^H])*?\bended_at\s*=`),
	regexp.MustCompile(`(?is)\bUPDATE\s+handoffs\b(?:[^W]|W[^H])*?\bstate\s*=\s*'abandoned'`),
}

func functionsForgettingTheSeat(path string, src any) (map[string]bool, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, err
	}
	ending := map[string]bool{}
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction {
			continue
		}
		ends, frees := false, false
		ast.Inspect(function, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.BasicLit:
				if text, err := strconv.Unquote(typed.Value); err == nil && typed.Kind == token.STRING {
					for _, pattern := range seatEndingSQL {
						ends = ends || pattern.MatchString(text)
					}
				}
			case *ast.CallExpr:
				if name, isName := typed.Fun.(*ast.Ident); isName {
					frees = frees || strings.HasPrefix(name.Name, "freeEndedSeats")
				}
			}
			return true
		})
		if ends {
			ending[function.Name.Name] = !frees
		}
	}
	return ending, nil
}

func TestEveryEndOfASessionFreesItsSeat(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		ending, err := functionsForgettingTheSeat(path, nil)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for name, forgets := range ending {
			found++
			if forgets {
				t.Errorf("%s: %s ends a session or abandons a handoff, and does not call freeEndedSeats: the seat would stay taken", path, name)
			}
		}
	}
	if found < 8 {
		t.Errorf("%d functions end a session or abandon a handoff, at least 8 are known: this test looks at the wrong place", found)
	}
}

func TestSeatGuardSeesAForgottenEnd(t *testing.T) {
	ending, err := functionsForgettingTheSeat("sample.go", "package sample\n"+
		"func close() { run(`UPDATE sessions SET last_seen_at = $1, ended_at = $1 WHERE id = $2`) }\n"+
		"func drop() { run(`UPDATE handoffs SET state = 'abandoned' WHERE id = $1`) }\n"+
		"func leave() { run(`UPDATE sessions SET ended_at = $1`); freeEndedSeats() }\n"+
		"func touch() { run(`UPDATE sessions SET last_seen_at = $1 WHERE ended_at = $2`) }\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ending) != 3 || !ending["close"] || !ending["drop"] || ending["leave"] {
		t.Errorf("found %v", ending)
	}
}
