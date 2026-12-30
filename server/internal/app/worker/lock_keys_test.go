package worker

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestWorkerLockKeysAreDistinct(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	owners := map[uint64]string{}
	count := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				valueSpec := spec.(*ast.ValueSpec)
				for i, ident := range valueSpec.Names {
					if !strings.HasPrefix(ident.Name, "lockKey") {
						continue
					}
					if i >= len(valueSpec.Values) {
						t.Fatalf("%s: %s has no explicit literal value", name, ident.Name)
					}
					lit, ok := valueSpec.Values[i].(*ast.BasicLit)
					if !ok {
						t.Fatalf("%s: %s must be an integer literal", name, ident.Name)
					}
					value, err := strconv.ParseUint(lit.Value, 0, 64)
					if err != nil {
						t.Fatalf("%s: %s: %v", name, ident.Name, err)
					}
					if other, dup := owners[value]; dup {
						t.Errorf("lock key %s (%#x) duplicates %s", ident.Name, value, other)
					}
					owners[value] = ident.Name
					count++
				}
			}
		}
	}
	if count == 0 {
		t.Fatal("no lockKey constants found")
	}
}
