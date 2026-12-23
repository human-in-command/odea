package webcontract

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// bodyRead is what a handler reads of the request body: the types it decodes
// JSON into, and what the generator could not follow.
type bodyRead struct {
	types []types.Type
	errs  []string
}

// bodyWalker follows the request and its body from a handler to the calls that
// decode it.
type bodyWalker struct {
	f     *routeFinder
	found map[string]types.Type
	errs  map[string]bool
	stack map[funcKey]bool
}

// bodyScope is the state of one function body: the variables that hold the
// request body or something read from it, what callers passed to interface
// parameters, and the decoders already used.
type bodyScope struct {
	pkg     *Package
	tainted map[types.Object]bool
	subst   map[types.Object][]types.Type
	decoded map[types.Object]bool
}

// readerFuncs return their first request-body argument in another form.
var readerFuncs = map[string]bool{
	"io.LimitReader": true, "io.NopCloser": true, "io.ReadAll": true, "bufio.NewReader": true,
	"bytes.NewReader": true, "bytes.TrimSpace": true, "encoding/json.NewDecoder": true,
}

// requestBodyRead lists what the functions named by a registered handler
// expression decode from the request body.
func (f *routeFinder) requestBodyRead(p *Package, handler ast.Expr) bodyRead {
	w := &bodyWalker{f: f, found: map[string]types.Type{}, errs: map[string]bool{}, stack: map[funcKey]bool{}}
	ast.Inspect(handler, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			w.walk(newBodyScope(p), x.Body)
			return false
		case *ast.Ident:
			if key, ok := funcKeyOf(p.Info.Uses[x]); ok {
				if entry, ok := f.bodies[key]; ok && !w.stack[key] {
					w.stack[key] = true
					w.walk(newBodyScope(entry.pkg), entry.decl.Body)
					delete(w.stack, key)
				}
			}
		}
		return true
	})
	read := bodyRead{types: sortedTypeSlice(w.found)}
	for e := range w.errs {
		read.errs = append(read.errs, e)
	}
	sort.Strings(read.errs)
	return read
}

func newBodyScope(p *Package) *bodyScope {
	return &bodyScope{pkg: p, tainted: map[types.Object]bool{}, decoded: map[types.Object]bool{}}
}

func (w *bodyWalker) walk(s *bodyScope, body ast.Node) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			w.taintAssigned(s, x)
		case *ast.CallExpr:
			w.call(s, x)
		}
		return true
	})
}

func (w *bodyWalker) taintAssigned(s *bodyScope, a *ast.AssignStmt) {
	for i, rhs := range a.Rhs {
		if !w.isBody(s, rhs) {
			continue
		}
		lhs := a.Lhs
		if len(a.Lhs) == len(a.Rhs) {
			lhs = a.Lhs[i : i+1]
		}
		for _, l := range lhs {
			id, ok := l.(*ast.Ident)
			if !ok {
				continue
			}
			obj := s.pkg.Info.Defs[id]
			if obj == nil {
				obj = s.pkg.Info.Uses[id]
			}
			if obj != nil && obj.Type().String() != "error" {
				s.tainted[obj] = true
			}
		}
	}
}

// isBody reports an expression that is the request body or is read from it.
func (w *bodyWalker) isBody(s *bodyScope, e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		return s.tainted[s.pkg.Info.Uses[x]]
	case *ast.SelectorExpr:
		return x.Sel.Name == "Body" && isRequest(s.pkg.Info.Types[x.X].Type)
	case *ast.SliceExpr:
		return w.isBody(s, x.X)
	case *ast.CallExpr:
		if !readerFuncs[w.qualified(s, x)] && w.qualified(s, x) != "net/http.MaxBytesReader" {
			return false
		}
		for _, arg := range x.Args {
			if w.isBody(s, arg) {
				return true
			}
		}
	}
	return false
}

func isRequest(t types.Type) bool {
	return t != nil && t.String() == "*net/http.Request"
}

// qualified is "package/path.Name" for a call of a package function.
func (w *bodyWalker) qualified(s *bodyScope, call *ast.CallExpr) string {
	fn, ok := w.f.object(s.pkg, call.Fun).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Type().(*types.Signature).Recv() != nil {
		return ""
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

func (w *bodyWalker) call(s *bodyScope, call *ast.CallExpr) {
	if w.decode(s, call) {
		return
	}
	name := w.qualified(s, call)
	if readerFuncs[name] || name == "net/http.MaxBytesReader" {
		return
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && w.isBody(s, sel.X) && sel.Sel.Name != "Close" && sel.Sel.Name != "Decode" {
		w.fail(s, call.Pos(), "the request body is read by "+types.ExprString(call.Fun))
		return
	}
	callee := w.f.object(s.pkg, call.Fun)
	key, ok := funcKeyOf(callee)
	entry, known := w.f.bodies[key]
	if ok && known {
		w.follow(s, entry, callee, call)
		return
	}
	switch callee.(type) {
	case *types.Func, *types.Var:
	default:
		return // a conversion or a builtin such as len
	}
	for _, arg := range call.Args {
		if w.isBody(s, arg) {
			w.fail(s, call.Pos(), "the request body is passed to "+types.ExprString(call.Fun)+", which the generator cannot follow")
		}
	}
}

// decode records the target of (*json.Decoder).Decode and json.Unmarshal when
// what is decoded comes from the request body. Only the first Decode of a
// decoder names the body: the next one checks for trailing data.
func (w *bodyWalker) decode(s *bodyScope, call *ast.CallExpr) bool {
	fn, ok := w.f.object(s.pkg, call.Fun).(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "encoding/json" {
		return false
	}
	var target ast.Expr
	switch sel, _ := call.Fun.(*ast.SelectorExpr); {
	case fn.Name() == "Unmarshal" && len(call.Args) == 2 && w.isBody(s, call.Args[0]):
		target = call.Args[1]
	case fn.Name() == "Decode" && sel != nil && w.isBody(s, sel.X) && len(call.Args) == 1:
		if id, ok := sel.X.(*ast.Ident); ok {
			obj := s.pkg.Info.Uses[id]
			if s.decoded[obj] {
				return true
			}
			s.decoded[obj] = true
		}
		target = call.Args[0]
	default:
		return false
	}
	for _, t := range w.f.argTypes(s.pkg, target, s.subst) {
		if p, ok := types.Unalias(t).(*types.Pointer); ok {
			t = p.Elem()
		}
		w.found[types.TypeString(t, nil)] = t
	}
	return true
}

// follow walks a callee that receives the request or its body.
func (w *bodyWalker) follow(s *bodyScope, entry funcBodyEntry, callee types.Object, call *ast.CallExpr) {
	key, _ := funcKeyOf(callee)
	params := calleeParamObjects(entry.pkg, entry.decl)
	next := newBodyScope(entry.pkg)
	receives := false
	for i, arg := range call.Args {
		body := w.isBody(s, arg)
		receives = receives || body || isRequest(s.pkg.Info.Types[arg].Type)
		if body && i < len(params) && params[i] != nil {
			next.tainted[params[i]] = true
		}
	}
	if !receives || w.stack[key] {
		return
	}
	next.subst = w.f.calleeSubst(s.pkg, entry.pkg, entry.decl, callee, call, s.subst)
	w.stack[key] = true
	w.walk(next, entry.decl.Body)
	delete(w.stack, key)
}

func (w *bodyWalker) fail(s *bodyScope, pos token.Pos, why string) {
	w.errs[fmt.Sprintf("%s at %s", why, strings.TrimSpace(s.pkg.Fset.Position(pos).String()))] = true
}

// handlerArea is the last element of the import path of the package that
// declares the handler: request bodies are switched to generation area by area.
func (f *routeFinder) handlerArea(p *Package, handler ast.Expr) (area, name string) {
	area, name = lastElement(p.Types.Path()), types.ExprString(handler)
	found := false
	ast.Inspect(handler, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok || found {
			return !found
		}
		if fn, ok := p.Info.Uses[id].(*types.Func); ok && fn.Pkg() != nil {
			if key, ok := funcKeyOf(fn); ok {
				if entry, ok := f.bodies[key]; ok && takesRequest(fn) {
					area, name, found = lastElement(entry.pkg.Types.Path()), fn.Name(), true
				}
			}
		}
		return true
	})
	return area, name
}

func takesRequest(fn *types.Func) bool {
	params := fn.Type().(*types.Signature).Params()
	for i := 0; i < params.Len(); i++ {
		if isRequest(params.At(i).Type()) {
			return true
		}
	}
	return false
}

func lastElement(path string) string {
	return path[strings.LastIndex(path, "/")+1:]
}
