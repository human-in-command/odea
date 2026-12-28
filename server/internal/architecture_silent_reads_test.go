package internal_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
	"testing"
)

// bestEffortMark exempts a read whose failure is deliberately left unsaid.
const bestEffortMark = "// best effort:"

// silentReads lists the lines of a file where a read through a port (x.field.Method
// returning a value and an error) drops its error. emptyReasons lists the
// best-effort marks that give no reason. No method name is interpreted.
func silentReads(filePath string, src []byte) (silent, emptyReasons []int, err error) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, filePath, src, parser.ParseComments)
	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", filePath, err)
	}
	exempt := make(map[int]bool)
	for _, group := range file.Comments {
		for _, comment := range group.List {
			reason, marked := strings.CutPrefix(comment.Text, bestEffortMark)
			if !marked {
				continue
			}
			line := fileSet.Position(comment.Pos()).Line
			if strings.TrimSpace(reason) == "" {
				emptyReasons = append(emptyReasons, line)
				continue
			}
			exempt[line] = true
		}
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if node != nil && dropsReadError(node) {
			if line := fileSet.Position(node.Pos()).Line; !exempt[line] {
				silent = append(silent, line)
			}
		}
		return true
	})
	sort.Ints(silent)
	return silent, emptyReasons, nil
}

func dropsReadError(node ast.Node) bool {
	switch typed := node.(type) {
	case *ast.AssignStmt:
		return discardsReadError(typed.Lhs, typed.Rhs)
	case *ast.ValueSpec:
		names := make([]ast.Expr, len(typed.Names))
		for index, name := range typed.Names {
			names[index] = name
		}
		return discardsReadError(names, typed.Values)
	case *ast.IfStmt:
		return comparesReadErrorOnly(typed)
	}
	return false
}

func discardsReadError(left, right []ast.Expr) bool {
	return len(left) >= 2 && len(right) == 1 && isPortCall(right[0]) && isIdent(left[len(left)-1], "_")
}

// A plain else block handles the failure of `err == nil`; an else if does only
// when it, or a branch after it, reads err.
func comparesReadErrorOnly(statement *ast.IfStmt) bool {
	assign, ok := statement.Init.(*ast.AssignStmt)
	if !ok || len(assign.Lhs) < 2 || len(assign.Rhs) != 1 || !isPortCall(assign.Rhs[0]) {
		return false
	}
	name, ok := assign.Lhs[len(assign.Lhs)-1].(*ast.Ident)
	if !ok || name.Name == "_" {
		return false
	}
	if _, plain := statement.Else.(*ast.BlockStmt); plain {
		return false
	}
	if statement.Else != nil && countUses(statement.Else, name.Name) > 0 {
		return false
	}
	comparisons := 0
	ast.Inspect(statement.Cond, func(node ast.Node) bool {
		if typed, ok := node.(*ast.BinaryExpr); ok &&
			typed.Op == token.EQL && isIdent(typed.X, name.Name) && isIdent(typed.Y, "nil") {
			comparisons++
		}
		return true
	})
	return comparisons > 0 && countUses(statement.Cond, name.Name) == comparisons
}

func countUses(root ast.Node, name string) int {
	uses := 0
	ast.Inspect(root, func(node ast.Node) bool {
		if ident, ok := node.(*ast.Ident); ok && ident.Name == name {
			uses++
		}
		return true
	})
	return uses
}

func isIdent(expression ast.Expr, name string) bool {
	ident, ok := expression.(*ast.Ident)
	return ok && ident.Name == name
}

// isPortCall reports whether the call goes through a field: x.field.Method(...).
func isPortCall(expression ast.Expr) bool {
	call, ok := expression.(*ast.CallExpr)
	if !ok {
		return false
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	_, onField := method.X.(*ast.SelectorExpr)
	return onField
}

func isSilentReadLayer(relative string) bool {
	return strings.HasPrefix(relative, "server/internal/app/") ||
		strings.HasPrefix(relative, "server/internal/adapters/httpapi/")
}

// checkSilentReads ratchets the silent reads of one file and returns its count.
func checkSilentReads(relative string, src []byte, allowed int, known bool) (int, []string) {
	silent, emptyReasons, err := silentReads(relative, src)
	if err != nil {
		return 0, []string{err.Error()}
	}
	const guide = "AGENT_GUIDES/server.md"
	var failures []string
	for _, line := range emptyReasons {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("%s:%d: best effort mark without a reason", relative, line),
			"a read that may fail silently says why",
			"write the reason after `"+bestEffortMark+"`", guide))
	}
	count := len(silent)
	if count > allowed {
		for _, line := range silent {
			failures = append(failures, formatArchFailure(
				fmt.Sprintf("%s:%d: read whose error is dropped (%d in this file, ceiling %d)", relative, line, count, allowed),
				"a failed read is not an empty answer",
				"handle the error (else branch or return it), or end the line with `"+bestEffortMark+" <reason>`", guide))
		}
	} else if known && count < allowed {
		failures = append(failures, formatArchFailure(
			fmt.Sprintf("%s:1: silent read ceiling %d is above the real count %d: lower the ceiling", relative, allowed, count),
			"a ceiling only goes down", "lower app_silent_reads in architecture_baseline.json", guide))
	}
	return count, failures
}

func TestSilentReads(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"dropped", "if v, err := s.stores.Users.Get(ctx); err == nil {\n\t\t_ = v\n\t}", 1},
		{"dropped with a condition", "if v, ok, err := s.kv.Get(ctx); err == nil && ok {\n\t\t_ = v\n\t}", 1},
		{"else if", "if s != nil {\n\t} else if v, err := s.kv.Get(ctx); err == nil {\n\t\t_ = v\n\t}", 1},
		{"else branch", "if v, err := s.kv.Get(ctx); err == nil {\n\t\t_ = v\n\t} else {\n\t\treturn\n\t}", 0},
		{"error also read", "if v, err := s.kv.Get(ctx); err == nil || isGone(err) {\n\t\t_ = v\n\t}", 0},
		{"failure handled", "if v, err := s.kv.Get(ctx); err != nil {\n\t\t_ = v\n\t}", 0},
		{"write without a value", "if err := s.kv.Set(ctx); err == nil {\n\t}", 0},
		{"package function", "if v, err := time.Parse(a, b); err == nil {\n\t\t_ = v\n\t}", 0},
		{"own method", "if v, err := s.list(ctx); err == nil {\n\t\t_ = v\n\t}", 0},
		{"marked", "if v, err := s.kv.Get(ctx); err == nil { // best effort: decoration only\n\t\t_ = v\n\t}", 0},
		{"discarded", "v, _ := s.kv.Get(ctx)\n\t_ = v", 1},
		{"discarded on reassignment", "_, _ = s.stores.Sessions.Patch(ctx)", 1},
		{"discarded in an if", "if v, _ := s.kv.Get(ctx); v != nil {\n\t}", 1},
		{"discarded in a declaration", "var v, _ = s.kv.Get(ctx)\n\t_ = v", 1},
		{"discarded and marked", "v, _ := s.kv.Get(ctx) // best effort: decoration only\n\t_ = v", 0},
		{"value discarded, error kept", "_, err := s.kv.Get(ctx)\n\t_ = err", 0},
		{"discarded write without a value", "_ = s.kv.Set(ctx)", 0},
		{"discarded own method", "v, _ := s.list(ctx)\n\t_ = v", 0},
		{"followed by else if", "if v, err := s.kv.Get(ctx); err == nil {\n\t\t_ = v\n\t} else if s != nil {\n\t}", 1},
		{"followed by else if and else", "if v, err := s.kv.Get(ctx); err == nil {\n\t\t_ = v\n\t} else if s != nil {\n\t} else {\n\t}", 1},
		{"else if reads the error", "if v, err := s.kv.Get(ctx); err == nil {\n\t\t_ = v\n\t} else if isGone(err) {\n\t}", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			silent, _, err := silentReads("a.go", []byte("package p\n\nfunc f() {\n\t"+test.body+"\n}\n"))
			if err != nil {
				t.Fatal(err)
			}
			if len(silent) != test.want {
				t.Fatalf("silent reads = %v, want %d", silent, test.want)
			}
		})
	}
}

func TestSilentReadsRatchet(t *testing.T) {
	t.Parallel()
	const relative = "server/internal/app/x/service.go"
	const src = "package p\n\nfunc f() {\n\tif v, err := s.kv.Get(); err == nil {\n\t\t_ = v\n\t}\n}\n"
	if _, failures := checkSilentReads(relative, []byte(src), 1, true); len(failures) != 0 {
		t.Fatalf("at the ceiling: %v", failures)
	}
	_, failures := checkSilentReads(relative, []byte(src), 0, false)
	if len(failures) != 1 {
		t.Fatalf("new silent read: %v", failures)
	}
	for _, want := range []string{relative + ":4:", "else branch", bestEffortMark} {
		if !strings.Contains(failures[0], want) {
			t.Fatalf("failure %q lacks %q", failures[0], want)
		}
	}
	if _, failures := checkSilentReads(relative, []byte(src), 2, true); len(failures) != 1 {
		t.Fatalf("ceiling above the count: %v", failures)
	}
	empty := strings.Replace(src, "== nil {", "== nil { "+bestEffortMark+"  ", 1)
	if _, failures := checkSilentReads(relative, []byte(empty), 1, true); len(failures) != 1 {
		t.Fatalf("empty reason: %v", failures)
	}
}

func TestSilentReadsGateFailsOnPlantedReads(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, relative, body string
	}{
		{"discarded error", "server/internal/app/x/service.go", "v, _ := s.kv.Get()\n\t_ = v"},
		{"else if", "server/internal/app/x/service.go", "if v, err := s.kv.Get(); err == nil {\n\t\t_ = v\n\t} else if s != nil {\n\t}"},
		{"controller", "server/internal/adapters/httpapi/x/handlers.go", "if v, err := s.deps.Decks.Get(); err == nil {\n\t\t_ = v\n\t}"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root, base := seedTree(t)
			writeSource(t, root, test.relative, "package x\n\nfunc f() {\n\t"+test.body+"\n}\n")
			expectFailure(t, checkArchitecture(root, base), test.relative+":4: read whose error is dropped")
		})
	}
}
