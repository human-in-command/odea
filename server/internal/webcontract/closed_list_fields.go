package webcontract

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

// closedListFieldNames lists JSON field names that normally carry a closed-list
// domain enum rather than free-form text.
var closedListFieldNames = map[string]bool{
	"state":                  true,
	"kind":                   true,
	"status":                 true,
	"level":                  true,
	"access_mode":            true,
	"effective_access_mode":  true,
	"billing_tier":           true,
	"detected_billing_tier":  true,
	"effective_billing_tier": true,
	"billing_tier_override":  true,
	"trigger_kind":           true,
	"thread_state":           true,
	"wake_mode":              true,
	"mode":                   true,
	"actor_kind":             true,
	"requester_kind":         true,
	"author_kind":            true,
}

// ClosedListStringField is a Go response struct field whose JSON name belongs to
// closedListFieldNames, whose leaf type is plain string, and that has no
// `// exception: <reason>` comment.
type ClosedListStringField struct {
	File  string
	Line  int
	Route string
	Path  string
	Field string
}

// String formats a ClosedListStringField for test output.
func (f ClosedListStringField) String() string {
	return fmt.Sprintf("%s:%d %s (%s %s)", f.File, f.Line, f.Field, f.Route, f.Path)
}

// ClosedListStringFields walks every JSON response type of every route of pkg
// under prefix (including routes with several response types) and reports each
// field whose JSON name is in closedListFieldNames, whose leaf type is plain
// string, and that lacks a written `// exception: <reason>` comment.
func ClosedListStringFields(pkg *Package, prefix string) ([]ClosedListStringField, error) {
	routes, err := Routes(pkg, prefix)
	if err != nil {
		return nil, err
	}
	fieldDocs := indexFieldComments(pkg)
	namedFieldDocs := map[namedFieldKey]string{}
	indexedPkgs := map[string]bool{}
	seenLoc := map[string]bool{}
	var out []ClosedListStringField
	for _, route := range routes {
		for _, ty := range route.Types {
			w := &closedListWalker{
				pkg:            pkg,
				fieldDocs:      fieldDocs,
				namedFieldDocs: namedFieldDocs,
				indexedPkgs:    indexedPkgs,
				route:          route.Pattern,
				seen:           map[string]bool{},
				seenLoc:        seenLoc,
				out:            &out,
			}
			w.value(ty, "$", 0)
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

type namedFieldKey struct {
	pkgPath   string
	typeName  string
	fieldName string
}

type closedListWalker struct {
	pkg            *Package
	fieldDocs      map[types.Object]string
	namedFieldDocs map[namedFieldKey]string
	indexedPkgs    map[string]bool
	route          string
	seen           map[string]bool
	seenLoc        map[string]bool
	out            *[]ClosedListStringField
}

func (w *closedListWalker) value(t types.Type, at string, depth int) {
	if depth > 12 {
		return
	}
	code := shapeOf(t)
	switch code.kind {
	case "array":
		w.value(code.elem, at+"[]", depth+1)
	case "map":
		w.value(code.elem, at+"{}", depth+1)
	case "object":
		if code.key != "" {
			if w.seen[code.key] {
				return
			}
			w.seen[code.key] = true
			defer delete(w.seen, code.key)
		}
		w.object(code.st, namedStructName(t), at, depth)
	}
}

func namedStructName(t types.Type) string {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if n, ok := t.(*types.Named); ok && n.Obj() != nil {
		return n.Obj().Name()
	}
	return ""
}

func (w *closedListWalker) fieldDoc(typeName string, obj types.Object) string {
	if obj == nil {
		return ""
	}
	if doc, ok := w.fieldDocs[obj]; ok {
		return doc
	}
	ownerPkg := obj.Pkg()
	if ownerPkg == nil || typeName == "" {
		return ""
	}
	pkgPath := ownerPkg.Path()
	if !w.indexedPkgs[pkgPath] {
		w.indexedPkgs[pkgPath] = true
		if dep, err := w.pkg.packageFor(ownerPkg); err == nil && dep != nil {
			indexNamedStructFieldDocs(pkgPath, dep.Files, w.namedFieldDocs)
		}
	}
	return w.namedFieldDocs[namedFieldKey{pkgPath: pkgPath, typeName: typeName, fieldName: obj.Name()}]
}

func indexNamedStructFieldDocs(pkgPath string, files []*ast.File, out map[namedFieldKey]string) {
	for _, file := range files {
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if st, ok := ts.Type.(*ast.StructType); ok && st.Fields != nil {
					indexStructTypeFieldDocs(pkgPath, ts.Name.Name, st, out)
				}
			}
		}
	}
}

func indexStructTypeFieldDocs(pkgPath, typeName string, st *ast.StructType, out map[namedFieldKey]string) {
	for _, field := range st.Fields.List {
		doc := strings.TrimSpace(field.Doc.Text() + "\n" + field.Comment.Text())
		if doc == "" {
			continue
		}
		for _, name := range field.Names {
			out[namedFieldKey{pkgPath: pkgPath, typeName: typeName, fieldName: name.Name}] = doc
		}
	}
}

func (w *closedListWalker) object(st *types.Struct, typeName, at string, depth int) {
	for _, f := range visibleFields(st) {
		path := at + "." + f.name
		if closedListFieldNames[f.name] && isPlainStringLeaf(f.typ) && !hasExceptionReason(w.fieldDoc(declaringTypeName(st, typeName, f.obj), f.obj)) {
			pos := w.pkg.positionFor(f.obj, f.pos)
			file := filepath.Base(pos.Filename)
			locKey := fmt.Sprintf("%s:%d", file, pos.Line)
			if !w.seenLoc[locKey] {
				w.seenLoc[locKey] = true
				*w.out = append(*w.out, ClosedListStringField{
					File:  file,
					Line:  pos.Line,
					Route: w.route,
					Path:  path,
					Field: f.name,
				})
			}
		}
		w.value(f.typ, path, depth+1)
	}
}

func indexFieldComments(pkg *Package) map[types.Object]string {
	out := map[types.Object]string{}
	pkgs, err := pkg.subpackages()
	if err != nil {
		pkgs = []*Package{pkg}
	}
	for _, p := range pkgs {
		indexStructFieldDocs(p, p.Files, out, func(field *ast.Field) string {
			return strings.TrimSpace(field.Doc.Text() + "\n" + field.Comment.Text())
		})
	}
	return out
}

func hasExceptionReason(comment string) bool {
	for _, line := range strings.Split(comment, "\n") {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(strings.ToLower(trimmed), "exception:"); ok {
			if strings.TrimSpace(rest) != "" {
				return true
			}
		}
	}
	return false
}

// declaringTypeName names the struct type that declares the field obj: typeName itself,
// or the embedded type the field is promoted from, whose comments hold its exception.
// A field found nowhere falls back to typeName.
func declaringTypeName(st *types.Struct, typeName string, obj types.Object) string {
	if name, ok := findDeclaringType(st, typeName, obj); ok {
		return name
	}
	return typeName
}

// findDeclaringType searches st, then the structs it embeds at any depth, for the field
// obj, and reports the name of the struct that declares it.
func findDeclaringType(st *types.Struct, typeName string, obj types.Object) (string, bool) {
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i) == obj {
			return typeName, true
		}
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() {
			continue
		}
		t := types.Unalias(f.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		sub, ok := t.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		if name, found := findDeclaringType(sub, namedStructName(t), obj); found {
			return name, true
		}
	}
	return "", false
}
