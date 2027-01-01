package webcontract

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

func TestOnlyATypeWithKnownValuesIsAClosedList(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "domain.go", `package domain
type SeatKey string
type Mode string
const Observe Mode = "observe"
type Checked string
func (Checked) Valid() bool { return true }
type Listed string
func AllListed() []Listed { return []Listed{"one"} }
`, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := Check("odea/fixture/domain", fset, []*ast.File{file}, &fakeImporter{fset: fset, done: map[string]*types.Package{}})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"SeatKey": false, "Mode": true, "Checked": true, "Listed": true} {
		if _, closed := namedDomainStringLeaf(pkg.Types.Scope().Lookup(name).Type()); closed != want {
			t.Errorf("%s: closed list = %v, want %v", name, closed, want)
		}
	}
}
