package webcontract

import (
	"go/types"
	"sort"
)

// unknownEventData is the one case of an event_data union that has no Go event
// behind it: the data of an event the server does not know, kept as stored.
const unknownEventData = "UnknownEventData"

// sealedImplementers lists the types of n's package that implement the sealed
// interface iface, sorted by name.
func sealedImplementers(n *types.Named, iface *types.Interface) []*types.Named {
	pkg := n.Obj().Pkg()
	if pkg == nil {
		return nil
	}
	var out []*types.Named
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() || types.IsInterface(tn.Type()) {
			continue
		}
		if named, ok := tn.Type().(*types.Named); ok && types.Implements(types.NewPointer(tn.Type()), iface) {
			out = append(out, named)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Obj().Name() < out[j].Obj().Name() })
	return out
}

// asUnion reads the union a WebContractAs type stands for: the sealed interface
// its method returns and the events that implement it.
func asUnion(t types.Type) ([]*types.Named, bool) {
	named, ok := types.Unalias(t).(*types.Named)
	if !ok {
		return nil, false
	}
	fn := method(named, asMethod)
	if fn == nil {
		return nil, false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Results().Len() != 1 {
		return nil, false
	}
	res, ok := types.Unalias(sig.Results().At(0).Type()).(*types.Named)
	if !ok {
		return nil, false
	}
	iface, ok := res.Underlying().(*types.Interface)
	if !ok {
		return nil, false
	}
	return sealedImplementers(res, iface), true
}
