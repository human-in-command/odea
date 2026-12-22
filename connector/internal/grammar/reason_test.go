package grammar

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
	"testing"

	"odea/shared/apiv3"
)

func TestParseSaysWhyItRefuses(t *testing.T) {
	g := testGrammar(t)
	for _, c := range []struct {
		argv string
		code apiv3.UsageReason
		name string
	}{
		{"s3cr3t", apiv3.UsageUnknownCommand, ""},
		{"read 5 --s3cr3t", apiv3.UsageUnknownOption, ""},
		{"read 5 --since", apiv3.UsageOptionWithoutValue, "since"},
		{"threads --all=1", apiv3.UsageOptionUnexpectedValue, "all"},
		{"read 5 -n 1 -n 2", apiv3.UsageOptionRepeated, "count"},
		{"feedback", apiv3.UsageOptionRequired, "category"},
		{"read", apiv3.UsageArgumentMissing, "thread"},
		{"invite 5", apiv3.UsageArgumentMissing, "addresses"},
		{"leave 5", apiv3.UsageArgumentMissing, "reason"},
		{"read 5 extra", apiv3.UsageArgumentExtra, ""},
		{"read s3cr3t", apiv3.UsageNotAnInteger, "thread"},
		{"read -5", apiv3.UsageNotPositive, "thread"},
		{"read 5 -n x", apiv3.UsageNotAnInteger, "count"},
		{"status 5 s3cr3t", apiv3.UsageNotAChoice, "state"},
	} {
		_, err := g.Parse(strings.Fields(c.argv))
		checkReason(t, c.argv, err, c.code, c.name)
	}
}

func TestValidateSaysWhyItRefuses(t *testing.T) {
	g := testGrammar(t)
	for _, c := range []struct {
		command, args string
		code          apiv3.UsageReason
		name          string
	}{
		{"s3cr3t", `{}`, apiv3.UsageUnknownCommand, ""},
		{"read", `[]`, apiv3.UsageArgumentMissing, ""},
		{"read", `{}`, apiv3.UsageArgumentMissing, "thread"},
		{"read", `{"thread":"5"}`, apiv3.UsageNotAnInteger, "thread"},
		{"read", `{"thread":-5}`, apiv3.UsageNotPositive, "thread"},
		{"invite", `{"thread":5}`, apiv3.UsageArgumentMissing, "addresses"},
		{"invite", `{"thread":5,"addresses":[1]}`, apiv3.UsageArgumentMissing, "addresses"},
		{"write", `{"thread":5,"summary":1}`, apiv3.UsageOptionWithoutValue, "summary"},
		{"write", `{"thread":5,"file":"x"}`, apiv3.UsageOptionWithoutValue, "file"},
		{"write", `{"thread":5,"file":[1]}`, apiv3.UsageOptionWithoutValue, "file"},
		{"feedback", `{}`, apiv3.UsageOptionRequired, "category"},
		{"feedback", `{"category":"s3cr3t"}`, apiv3.UsageNotAChoice, "category"},
	} {
		_, err := g.Validate(c.command, []byte(c.args))
		checkReason(t, c.command+" "+c.args, err, c.code, c.name)
	}
}

func checkReason(t *testing.T, call string, err error, code apiv3.UsageReason, name string) {
	t.Helper()
	var u *UsageError
	if !errors.As(err, &u) {
		t.Errorf("%s: no usage error (%v)", call, err)
		return
	}
	if u.Code != code || u.Name != name {
		t.Errorf("%s: %q %q, want %q %q", call, u.Code, u.Name, code, name)
	}
}

// An error added to parse.go without a reason fails here: it is built by
// fault, or as a literal that sets Code.
func TestEveryErrorOfParseHasAReason(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "parse.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if f, ok := x.Fun.(*ast.Ident); ok && f.Name == "usage" {
				t.Errorf("parse.go: usage() gives no reason, use fault()")
			}
		case *ast.CompositeLit:
			if f, ok := x.Type.(*ast.Ident); ok && f.Name == "UsageError" && !setsField(x, "Code") {
				t.Errorf("parse.go: a UsageError without Code")
			}
		}
		return true
	})
}

func setsField(lit *ast.CompositeLit, field string) bool {
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if k, ok := kv.Key.(*ast.Ident); ok && k.Name == field {
				return true
			}
		}
	}
	return false
}

// The longest slug a name of the grammar can give is stored whole.
func TestGrammarNamesFitTheUsageSlug(t *testing.T) {
	g := testGrammar(t)
	plain := regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	longest := 0
	for _, r := range apiv3.AllUsageReasons() {
		longest = max(longest, len(r.Slug("")))
	}
	check := func(command, name string) {
		if !plain.MatchString(name) || longest+1+len(name) > 64 {
			t.Errorf("%s: %q does not fit a usage slug", command, name)
		}
	}
	for i := range g.Commands {
		c := &g.Commands[i]
		for k := range c.Args {
			check(c.Name, c.Args[k].Name)
		}
		all, _ := g.commandOptions(c)
		for _, o := range all {
			check(c.Name, o.Name)
		}
	}
}
