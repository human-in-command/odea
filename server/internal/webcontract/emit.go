package webcontract

import (
	"bytes"
	"fmt"
	"go/types"
	"sort"
	"strings"

	yaml "go.yaml.in/yaml/v3"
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

// EmitEventSchemas writes the OpenAPI schemas of the event_data union of pkg: the
// EventData oneOf, one schema per event and the schemas they use. It is how the
// hand-written file gets them; Compare then keeps both in step.
func EmitEventSchemas(pkg *Package) (string, error) {
	var union []*types.Named
	scope := pkg.Types.Scope()
	for _, name := range scope.Names() {
		if tn, ok := scope.Lookup(name).(*types.TypeName); ok {
			if members, ok := asUnion(tn.Type()); ok {
				union = members
			}
		}
	}
	if len(union) == 0 {
		return "", fmt.Errorf("no type with a %s method in %s", asMethod, pkg.Types.Path())
	}
	e := &emitter{pkg: pkg, out: map[string]any{}, owners: map[string]string{}}
	branches := []any{}
	for _, m := range union {
		branches = append(branches, map[string]any{"$ref": ref(m.Obj().Name())})
		e.component(m)
	}
	branches = append(branches, map[string]any{"$ref": ref(unknownEventData)})
	e.out[unknownEventData] = map[string]any{"type": "object", "additionalProperties": true}
	e.out["EventData"] = map[string]any{"oneOf": branches}
	if e.err != nil {
		return "", e.err
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(e.out); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimRight(buf.String(), "\n"), "\n") {
		b.WriteString("    " + line + "\n")
	}
	return b.String(), nil
}

func ref(name string) string { return "#/components/schemas/" + name }

type emitter struct {
	pkg    *Package
	out    map[string]any
	owners map[string]string
	err    error
}

// component emits the schema of a named struct once, under its Go name.
func (e *emitter) component(n *types.Named) {
	name := n.Obj().Name()
	key := types.TypeString(n, nil)
	if owner, taken := e.owners[name]; taken {
		if owner != key {
			e.err = fmt.Errorf("%s and %s are both named %s", owner, key, name)
		}
		return
	}
	e.owners[name] = key
	st, _ := n.Underlying().(*types.Struct)
	props := map[string]any{}
	var required []string
	for _, f := range visibleFields(st) {
		optional, nullable := keyPresence(f)
		schema := e.schema(f.typ)
		if nullable {
			schema = map[string]any{"allOf": []any{schema}, "nullable": true}
		}
		props[f.name] = schema
		if !optional {
			required = append(required, f.name)
		}
	}
	sort.Strings(required)
	obj := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		obj["required"] = required
	}
	e.out[name] = obj
}

// schema is the inline schema of a Go type, a reference for a named struct.
func (e *emitter) schema(t types.Type) map[string]any {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if n, ok := t.(*types.Named); ok {
		if schema, done := e.named(n); done {
			return schema
		}
	}
	return e.underlying(t.Underlying())
}

// named is the schema of a named type that has its own: a type that marshals
// itself, a struct (a reference) or a closed list of strings.
func (e *emitter) named(n *types.Named) (map[string]any, bool) {
	if implements(n, "MarshalJSON") || implements(n, "MarshalText") || implements(n, declareMethod) {
		if implements(n, "MarshalText") && !implements(n, "MarshalJSON") {
			return map[string]any{"type": "string"}, true
		}
		return map[string]any{}, true
	}
	if _, isStruct := n.Underlying().(*types.Struct); isStruct {
		e.component(n)
		return map[string]any{"$ref": ref(n.Obj().Name())}, true
	}
	if b, ok := n.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
		values, err := closedValues(e.pkg, n)
		if err != nil {
			if e.err == nil {
				e.err = err
			}
			return nil, false
		}
		if len(values) > 0 {
			enum := make([]any, len(values))
			for i, v := range values {
				enum[i] = strings.ReplaceAll(strings.Trim(v, "'"), `\'`, "'")
			}
			return map[string]any{"type": "string", "enum": enum}, true
		}
	}
	return nil, false
}

// underlying is the schema of the structure of a type.
func (e *emitter) underlying(t types.Type) map[string]any {
	switch u := t.(type) {
	case *types.Basic:
		return basicSchema(u)
	case *types.Slice:
		if b, ok := types.Unalias(u.Elem()).(*types.Basic); ok && b.Kind() == types.Byte {
			return map[string]any{"type": "string"}
		}
		return map[string]any{"type": "array", "items": e.schema(u.Elem())}
	case *types.Array:
		return map[string]any{"type": "array", "items": e.schema(u.Elem())}
	case *types.Map:
		return map[string]any{"type": "object", "additionalProperties": e.schema(u.Elem())}
	case *types.Struct:
		return map[string]any{"type": "object"}
	}
	return map[string]any{}
}

func basicSchema(b *types.Basic) map[string]any {
	switch {
	case b.Info()&types.IsBoolean != 0:
		return map[string]any{"type": "boolean"}
	case b.Info()&types.IsString != 0:
		return map[string]any{"type": "string"}
	case b.Info()&types.IsInteger != 0:
		return map[string]any{"type": "integer"}
	case b.Info()&types.IsNumeric != 0:
		return map[string]any{"type": "number"}
	}
	return map[string]any{}
}
