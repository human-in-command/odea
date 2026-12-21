package webcontract

import (
	"go/types"
	"testing"
)

func namedIn(pkg *types.Package, name string, underlying types.Type) *types.Named {
	return types.NewNamed(types.NewTypeName(0, pkg, name, nil), underlying, nil)
}

// Moving a type to the shared HTTP package keeps its name in the contract; a
// domain sub-package still prefixes it.
func TestClaimTypeNameIgnoresTheSharedPackage(t *testing.T) {
	root := types.NewPackage("odea/fixture/api", "api")
	for _, c := range []struct{ path, pkg, want string }{
		{"odea/fixture/api/httpx", "httpx", "Presence"},
		{"odea/fixture/api/incidents", "incidents", "IncidentsPresence"},
	} {
		n := namedIn(types.NewPackage(c.path, c.pkg), "presence", types.NewStruct(nil, nil))
		got, err := claimTypeName(root, n, map[string]string{})
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.path, got, err, c.want)
		}
	}
}

// A wrapper that only adds a sealing method stands for the type it embeds.
func TestWireMemberUnwrapsAnEmbeddedPointer(t *testing.T) {
	pkg := types.NewPackage("odea/fixture/api", "api")
	inner := namedIn(pkg, "Presence", types.NewStruct(nil, nil))
	field := types.NewField(0, pkg, "Presence", types.NewPointer(inner), true)
	wrapper := namedIn(pkg, "participantPresence", types.NewStruct([]*types.Var{field}, nil))
	if got := wireMember(wrapper); got != inner {
		t.Errorf("wrapper: got %v, want %v", got, inner)
	}
	if got := wireMember(inner); got != inner {
		t.Errorf("plain struct: got %v, want itself", got)
	}
}
