package webcontract

import (
	"fmt"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

// PlainEnumField is a Go response struct field typed as plain string while its
// OpenAPI schema declares a string enum.
type PlainEnumField struct {
	File  string
	Line  int
	Route string
	Path  string
}

// String formats a PlainEnumField for test output.
func (p PlainEnumField) String() string {
	return fmt.Sprintf("%s:%d (%s %s)", p.File, p.Line, p.Route, p.Path)
}

// PlainEnumFields walks every single-type JSON route of pkg under prefix and
// reports each plain string field whose OpenAPI schema declares a string enum.
func PlainEnumFields(pkg *Package, prefix string, spec *Spec) ([]PlainEnumField, error) {
	routes, err := Routes(pkg, prefix)
	if err != nil {
		return nil, err
	}
	seenLoc := map[string]bool{}
	var out []PlainEnumField
	for _, route := range routes {
		if len(route.Types) != 1 {
			continue
		}
		method, path, hasMethod := strings.Cut(route.Pattern, " ")
		if !hasMethod {
			method, path = "", route.Pattern
		}
		op, ok := spec.ops[opKey(method, path)]
		if !ok || op.schema == nil {
			continue
		}
		w := &enumWalker{
			pkg:     pkg,
			spec:    spec,
			route:   route.Pattern,
			seen:    map[string]bool{},
			seenLoc: seenLoc,
			out:     &out,
		}
		w.value(route.Types[0], op.schema, "$")
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Route != out[j].Route {
			return out[i].Route < out[j].Route
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

type enumWalker struct {
	pkg     *Package
	spec    *Spec
	route   string
	seen    map[string]bool
	seenLoc map[string]bool
	out     *[]PlainEnumField
}

func (w *enumWalker) value(t types.Type, schema any, at string) {
	code := shapeOf(t)
	doc := w.spec.shape(schema)
	if code.kind == "" || doc.kind == "" {
		return
	}
	switch code.kind {
	case "array":
		w.value(code.elem, doc.items, at+"[]")
	case "map":
		w.value(code.elem, doc.additional, at+"{}")
	case "object":
		if code.key != "" {
			if w.seen[code.key] {
				return
			}
			w.seen[code.key] = true
			defer delete(w.seen, code.key)
		}
		w.object(code.st, doc, at)
	}
}

func (w *enumWalker) object(st *types.Struct, doc specShape, at string) {
	for _, f := range visibleFields(st) {
		path := at + "." + f.name
		prop, ok := doc.props[f.name]
		if !ok {
			continue
		}
		if isPlainStringLeaf(f.typ) && w.schemaLeafHasEnum(prop, f.typ) {
			pos := w.pkg.positionFor(f.obj, f.pos)
			file := filepath.Base(pos.Filename)
			locKey := fmt.Sprintf("%s:%d", file, pos.Line)
			if !w.seenLoc[locKey] {
				w.seenLoc[locKey] = true
				*w.out = append(*w.out, PlainEnumField{
					File:  file,
					Line:  pos.Line,
					Route: w.route,
					Path:  path,
				})
			}
		}
		w.value(f.typ, prop, path)
	}
}

// isPlainStringLeaf reports whether t (after unwrapping pointers, slices, arrays,
// and maps) is the built-in string type rather than a named string type.
func isPlainStringLeaf(t types.Type) bool {
	for {
		t = types.Unalias(t)
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		case *types.Array:
			t = u.Elem()
		case *types.Map:
			t = u.Elem()
		case *types.Basic:
			return u.Kind() == types.String
		default:
			return false
		}
	}
}

func (w *enumWalker) schemaLeafHasEnum(schema any, t types.Type) bool {
	for {
		t = types.Unalias(t)
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			doc := w.spec.shape(schema)
			if doc.items == nil {
				return false
			}
			schema = doc.items
			t = u.Elem()
		case *types.Array:
			doc := w.spec.shape(schema)
			if doc.items == nil {
				return false
			}
			schema = doc.items
			t = u.Elem()
		case *types.Map:
			doc := w.spec.shape(schema)
			if doc.additional == nil {
				return false
			}
			schema = doc.additional
			t = u.Elem()
		default:
			return w.spec.shape(schema).hasEnum
		}
	}
}

// NamedEnumMissingSpec is a Go response struct field typed with a named
// domain string enum whose OpenAPI schema property does not declare an enum.
type NamedEnumMissingSpec struct {
	File     string
	Line     int
	Route    string
	Path     string
	TypeName string
}

// String formats a NamedEnumMissingSpec for test output.
func (m NamedEnumMissingSpec) String() string {
	return fmt.Sprintf("%s:%d %s (%s %s)", m.File, m.Line, m.TypeName, m.Route, m.Path)
}

// NamedEnumFieldsMissingSpec walks every route of pkg under prefix that has an
// OpenAPI schema (including multi-type routes) and reports fields typed with a
// named domain string type whose OpenAPI schema property has no enum.
func NamedEnumFieldsMissingSpec(pkg *Package, prefix string, spec *Spec) ([]NamedEnumMissingSpec, error) {
	routes, err := Routes(pkg, prefix)
	if err != nil {
		return nil, err
	}
	seenLoc := map[string]bool{}
	var out []NamedEnumMissingSpec
	for _, route := range routes {
		method, path, hasMethod := strings.Cut(route.Pattern, " ")
		if !hasMethod {
			method, path = "", route.Pattern
		}
		op, ok := spec.ops[opKey(method, path)]
		if !ok || op.schema == nil {
			continue
		}
		for _, ty := range route.Types {
			w := &missingEnumWalker{
				pkg:     pkg,
				spec:    spec,
				route:   route.Pattern,
				seen:    map[string]bool{},
				seenLoc: seenLoc,
				out:     &out,
			}
			w.value(ty, op.schema, "$")
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Route != out[j].Route {
			return out[i].Route < out[j].Route
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

type missingEnumWalker struct {
	pkg     *Package
	spec    *Spec
	route   string
	seen    map[string]bool
	seenLoc map[string]bool
	out     *[]NamedEnumMissingSpec
}

func (w *missingEnumWalker) value(t types.Type, schema any, at string) {
	code := shapeOf(t)
	doc := w.spec.shape(schema)
	if code.kind == "" || doc.kind == "" {
		return
	}
	switch code.kind {
	case "array":
		w.value(code.elem, doc.items, at+"[]")
	case "map":
		w.value(code.elem, doc.additional, at+"{}")
	case "object":
		if code.key != "" {
			if w.seen[code.key] {
				return
			}
			w.seen[code.key] = true
			defer delete(w.seen, code.key)
		}
		w.object(code.st, doc, at)
	}
}

func (w *missingEnumWalker) object(st *types.Struct, doc specShape, at string) {
	ew := &enumWalker{pkg: w.pkg, spec: w.spec}
	for _, f := range visibleFields(st) {
		path := at + "." + f.name
		prop, ok := doc.props[f.name]
		if !ok {
			continue
		}
		if typeName, isNamed := namedDomainStringLeaf(f.typ); isNamed && !ew.schemaLeafHasEnum(prop, f.typ) {
			pos := w.pkg.positionFor(f.obj, f.pos)
			file := filepath.Base(pos.Filename)
			locKey := fmt.Sprintf("%s:%d:%s", file, pos.Line, w.route)
			if !w.seenLoc[locKey] {
				w.seenLoc[locKey] = true
				*w.out = append(*w.out, NamedEnumMissingSpec{
					File:     file,
					Line:     pos.Line,
					Route:    w.route,
					Path:     path,
					TypeName: typeName,
				})
			}
		}
		w.value(f.typ, prop, path)
	}
}

func namedDomainStringLeaf(t types.Type) (string, bool) {
	for {
		t = types.Unalias(t)
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		case *types.Array:
			t = u.Elem()
		case *types.Map:
			t = u.Elem()
		case *types.Named:
			basic, ok := u.Underlying().(*types.Basic)
			if !ok || basic.Kind() != types.String {
				return "", false
			}
			if obj := u.Obj(); obj != nil && obj.Pkg() != nil && strings.HasSuffix(obj.Pkg().Path(), "/domain") {
				return obj.Name(), true
			}
			return "", false
		default:
			return "", false
		}
	}
}
