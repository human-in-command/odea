package webcontract

import (
	"go/token"
	"go/types"
	"testing"
)

// A closed-list field promoted from an embedded struct is documented on the struct
// that declares it, not on the one that embeds it.
func TestDeclaringTypeName(t *testing.T) {
	pkg := types.NewPackage("example.test/api", "api")
	field := func(name string) *types.Var {
		return types.NewField(token.NoPos, pkg, name, types.Typ[types.String], false)
	}
	named := func(name string, fields ...*types.Var) *types.Named {
		return types.NewNamed(types.NewTypeName(token.NoPos, pkg, name, nil), types.NewStruct(fields, nil), nil)
	}
	embed := func(t types.Type) *types.Var {
		return types.NewField(token.NoPos, pkg, namedStructName(t), t, true)
	}
	check := func(name string, st *types.Struct, obj *types.Var, want string) {
		t.Helper()
		if got := declaringTypeName(st, "Outer", obj); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}

	status, other, own := field("Status"), field("Other"), field("State")
	inner := named("Inner", status)
	check("promoted field", types.NewStruct([]*types.Var{embed(inner), own}, nil), status, "Inner")
	check("own field", types.NewStruct([]*types.Var{embed(inner), own}, nil), own, "Outer")

	first := named("First", other)
	check("second embedded type", types.NewStruct([]*types.Var{embed(first), embed(inner)}, nil), status, "Inner")
	check("through a pointer", types.NewStruct([]*types.Var{embed(first), embed(types.NewPointer(inner))}, nil), status, "Inner")

	middle := named("Middle", embed(inner))
	check("two levels", types.NewStruct([]*types.Var{embed(first), embed(middle)}, nil), status, "Inner")

	// the first embedded type holds a field of the same name: it is not the one asked for
	lookalike := field("Status")
	wrong := named("Wrong", lookalike)
	check("same name on another type", types.NewStruct([]*types.Var{embed(wrong), embed(inner)}, nil), status, "Inner")
	check("same name, other direction", types.NewStruct([]*types.Var{embed(inner), embed(wrong)}, nil), lookalike, "Wrong")

	check("unknown field falls back", types.NewStruct([]*types.Var{embed(inner)}, nil), field("Stranger"), "Outer")
}
