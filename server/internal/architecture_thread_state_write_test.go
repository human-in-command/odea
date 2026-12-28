package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var threadStateUpdate = regexp.MustCompile(`(?is)\bUPDATE\s+threads\b(?:[^W]|W[^H])*?\b(state|subject|access|team_visibility|closed_at|closed_by|closed_reason|reopened_at|conclusion)\s*=`)

var threadStateWriters = []string{
	"CloseThread", "ReopenThread", "RenameThreadSubject", "SetThreadAccessMode",
	"OpenThreadToTeam", "RejectPendingEntryRequest",
}

func threadStateWrites(src []byte) ([]string, error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "source.go", src, 0)
	if err != nil {
		return nil, err
	}
	var writes []string
	ast.Inspect(file, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.BasicLit:
			if typed.Kind != token.STRING {
				return true
			}
			if text, err := strconv.Unquote(typed.Value); err == nil && threadStateUpdate.MatchString(text) {
				writes = append(writes, "updates the state of a thread in SQL")
			}
		case *ast.SelectorExpr:
			if slices.Contains(threadStateWriters, typed.Sel.Name) {
				writes = append(writes, "calls "+typed.Sel.Name)
			}
		}
		return true
	})
	return writes, nil
}

func TestInterfaceWritesNoThreadState(t *testing.T) {
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	internal := filepath.Join(root, "server", "internal")
	files, err := filepath.Glob(filepath.Join(internal, "app", "ui", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	repos, err := filepath.Glob(filepath.Join(internal, "adapters", "postgres", "ui_*.go"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 || len(repos) == 0 {
		t.Fatal("no interface file found: the guard no longer looks at the right place")
	}
	for _, path := range append(files, repos...) {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		writes, err := threadStateWrites(src)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, write := range writes {
			t.Errorf("%s %s: a thread state is written through app/messaging only", path, write)
		}
	}
}

func TestThreadStateWritesDetector(t *testing.T) {
	for source, want := range map[string]int{
		"package p\nvar q = `UPDATE threads SET access = $1 WHERE id = $2`":                             1,
		"package p\nvar q = `UPDATE threads\n SET last_activity_at = $1, state = 'closed' WHERE id=$2`": 1,
		"package p\nvar q = `UPDATE threads SET last_message_id = $1 WHERE id = $2 AND state = 'open'`": 0,
		"package p\nfunc f() { repo.CloseThread() }":                                                    1,
		"package p\nfunc f() { repo.PinThread() }":                                                      0,
	} {
		writes, err := threadStateWrites([]byte(source))
		if err != nil || len(writes) != want {
			t.Errorf("threadStateWrites(%q) = %v, %v, want %d", source, writes, err, want)
		}
	}
}
