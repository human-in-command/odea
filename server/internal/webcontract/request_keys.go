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
// Every use of the map is recognised, or its keys cannot be listed.

type keyReader struct {
	decls map[types.Object]*ast.FuncDecl
	info  *types.Info
	fset  *token.FileSet
	keys  map[string]bool
	// active guards against a function that calls itself.
	active map[*ast.FuncDecl]bool
	// opaque: the uses whose keys cannot be listed.
	opaque []string
}

// keyScope is one function being read: the constants its parameters were given.
type keyScope struct {
	params map[types.Object]string
	// known are the expressions of the map whose use has been accounted for.
	known map[ast.Expr]bool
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
		r := &keyReader{decls: map[types.Object]*ast.FuncDecl{}, info: p.Info, fset: p.Fset,
			keys: out, active: map[*ast.FuncDecl]bool{}}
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
			r.read(fd, map[types.Object]string{})
		}
		opaque = append(opaque, r.opaque...)
	}
	slices.Sort(opaque)
	return slices.Sorted(maps.Keys(out)), slices.Compact(opaque), nil
}

func (r *keyReader) fail(n ast.Node) {
	r.opaque = append(r.opaque, r.fset.Position(n.Pos()).String())
}

func (r *keyReader) read(fd *ast.FuncDecl, params map[types.Object]string) {
	if r.active[fd] {
		r.fail(fd)
		return
	}
	r.active[fd] = true
	defer delete(r.active, fd)
	r.forgetChanged(fd.Body, params)
	s := keyScope{params: params, known: map[ast.Expr]bool{}}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IndexExpr:
			r.index(s, n)
		case *ast.CallExpr:
			r.call(s, n)
		case *ast.ValueSpec:
			for _, name := range n.Names {
				s.known[name] = true
			}
		case *ast.ParenExpr:
			if s.known[n] {
				s.known[n.X] = true
			}
		case *ast.StarExpr:
			if s.known[n] {
				s.known[n.X] = true
			}
		case *ast.Ident:
			if !s.known[n] && r.isBodyMap(n) {
				r.fail(n)
			}
		}
		return true
	})
}

// forgetChanged drops the parameters the body assigns or takes the address of:
// they no longer hold what the caller gave.
func (r *keyReader) forgetChanged(body *ast.BlockStmt, params map[types.Object]string) {
	drop := func(e ast.Expr) {
		if id, ok := e.(*ast.Ident); ok {
			delete(params, r.info.Uses[id])
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				drop(lhs)
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				drop(n.X)
			}
		}
		return true
	})
}

// constantOf is the string e is known to hold.
func (r *keyReader) constantOf(s keyScope, e ast.Expr) (string, bool) {
	if value := r.info.Types[e].Value; value != nil && value.Kind() == constant.String {
		return constant.StringVal(value), true
	}
	if id, ok := e.(*ast.Ident); ok {
		text, known := s.params[r.info.Uses[id]]
		return text, known
	}
	return "", false
}

func (r *keyReader) index(s keyScope, n *ast.IndexExpr) {
	if !r.isBodyMap(n.X) {
		return
	}
	s.known[n.X] = true
	if key, ok := r.constantOf(s, n.Index); ok {
		r.keys[key] = true
		return
	}
	r.fail(n)
}

// call accepts the map in len, in a decoder, and in a function of the package
// that takes it as a map and is read in turn.
func (r *keyReader) call(s keyScope, call *ast.CallExpr) {
	at := -1
	for i, arg := range call.Args {
		inner := arg
		if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.AND {
			inner = u.X
		}
		if r.isBodyMap(inner) {
			s.known[inner], at = true, i
		}
	}
	if at < 0 || r.isLen(call) {
		return
	}
	var name *ast.Ident
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		name = fun
	case *ast.SelectorExpr:
		if sel, ok := r.info.Selections[fun]; !ok || sel.Kind() == types.MethodVal {
			name = fun.Sel
		}
	}
	if name == nil {
		r.fail(call)
		return
	}
	if _, addressed := call.Args[at].(*ast.UnaryExpr); addressed && r.decoder(s, r.info.Uses[name], call, at) {
		return
	}
	r.follow(s, r.info.Uses[name], call, at)
}

func (r *keyReader) isLen(call *ast.CallExpr) bool {
	id, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := r.info.Uses[id].(*types.Builtin)
	return ok && builtin.Name() == "len"
}

// decoder accepts the two ways of filling the map. The keys DecodeJSONKeys is
// given are keys the handler reads.
func (r *keyReader) decoder(s keyScope, fn types.Object, call *ast.CallExpr, at int) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	if fn.Pkg().Path() == "encoding/json" {
		return true
	}
	if lastElement(fn.Pkg().Path()) != "httpx" || !strings.HasPrefix(fn.Name(), "DecodeJSON") {
		return false
	}
	// After the map comes the size limit, then the keys.
	for _, arg := range call.Args[min(at+2, len(call.Args)):] {
		if key, ok := r.constantOf(s, arg); ok {
			r.keys[key] = true
		} else {
			r.fail(arg)
		}
	}
	return true
}

func (r *keyReader) follow(s keyScope, fn types.Object, call *ast.CallExpr, at int) {
	fd := r.decls[fn]
	if fd == nil {
		r.fail(call)
		return
	}
	sig := fn.Type().(*types.Signature)
	if sig.Variadic() || sig.Params().Len() != len(call.Args) || !takesBodyMap(sig.Params().At(at).Type()) {
		r.fail(call)
		return
	}
	params := map[types.Object]string{}
	for i, arg := range call.Args {
		if text, ok := r.constantOf(s, arg); ok {
			params[sig.Params().At(i)] = text
		}
	}
	r.read(fd, params)
}

func takesBodyMap(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	return types.TypeString(t, nil) == "map[string]encoding/json.RawMessage"
}

func (r *keyReader) isBodyMap(e ast.Expr) bool {
	t := r.info.TypeOf(e)
	if t == nil {
		return false
	}
	_, ok := t.Underlying().(*types.Map)
	return ok && types.TypeString(t.Underlying(), nil) == "map[string]encoding/json.RawMessage"
}
