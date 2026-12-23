package webcontract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"
)

// A body decoded into a map has no struct to read its fields from: the document
// is written from a declared one, and the keys the handler reads must be its.

// isKeyName tells a key from the other constants passed along with the map, the
// texts of a refusal.
func isKeyName(s string) bool {
	return s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789_") == ""
}

type keyReader struct {
	decls map[types.Object]*ast.FuncDecl
	info  *types.Info
	keys  map[string]bool
	seen  map[*ast.FuncDecl]bool
	// opaque: the map is used in a way whose keys cannot be listed.
	opaque []string
	fset   *token.FileSet
}

// mapKeysRead lists the keys the handlers of this name read from their
// map[string]json.RawMessage, following it into the functions of the package.
func mapKeysRead(pkg *Package, handler string) (keys, opaque []string, err error) {
	packages, err := pkg.subpackages()
	if err != nil {
		return nil, nil, err
	}
	out := map[string]bool{}
	for _, p := range append(packages, pkg) {
		r := &keyReader{decls: map[types.Object]*ast.FuncDecl{}, info: p.Info, keys: out, seen: map[*ast.FuncDecl]bool{}, fset: p.Fset}
		var entries []*ast.FuncDecl
		for _, file := range p.Files {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				r.decls[p.Info.Defs[fd.Name]] = fd
				if fd.Name.Name == handler {
					entries = append(entries, fd)
				}
			}
		}
		for _, fd := range entries {
			r.read(fd)
		}
		opaque = append(opaque, r.opaque...)
	}
	return slices.Sorted(maps.Keys(out)), opaque, nil
}

func (r *keyReader) read(fd *ast.FuncDecl) {
	if r.seen[fd] {
		return
	}
	r.seen[fd] = true
	known := map[ast.Expr]bool{}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IndexExpr:
			if r.isBodyMap(n.X) {
				known[n.X] = true
				r.add(n.Index)
			}
		case *ast.CallExpr:
			r.call(n, known)
		case *ast.ValueSpec:
			for _, name := range n.Names {
				known[name] = true
			}
		case *ast.Ident:
			if !known[n] && r.isBodyMap(n) {
				r.opaque = append(r.opaque, r.fset.Position(n.Pos()).String())
			}
		}
		return true
	})
}

// call reads the constant keys passed along with the map, and follows it.
func (r *keyReader) call(call *ast.CallExpr, known map[ast.Expr]bool) {
	passed := false
	for _, arg := range call.Args {
		if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.AND {
			arg = u.X
		}
		if r.isBodyMap(arg) {
			known[arg], passed = true, true
		}
	}
	if !passed {
		return
	}
	for _, arg := range call.Args {
		r.add(arg)
	}
	var name *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		name = fun
	case *ast.SelectorExpr:
		name = fun.Sel
	}
	if name != nil {
		if fd := r.decls[r.info.Uses[name]]; fd != nil {
			r.read(fd)
		}
	}
}

func (r *keyReader) add(e ast.Expr) {
	value := r.info.Types[e].Value
	if value == nil || value.Kind() != constant.String {
		return
	}
	if key := constant.StringVal(value); isKeyName(key) {
		r.keys[key] = true
	}
}

func (r *keyReader) isBodyMap(e ast.Expr) bool {
	t := r.info.TypeOf(e)
	if t == nil {
		return false
	}
	m, ok := t.Underlying().(*types.Map)
	return ok && types.TypeString(m, nil) == "map[string]encoding/json.RawMessage"
}
