package webcontract

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"sort"
	"strings"
)

// bodyRead is what a handler reads of the request body: the types it decodes
// JSON into, whether it reads a form, takes it as text or streams the bytes as
// they come, and what the generator could not follow.
type bodyRead struct {
	types []types.Type
	form  bool
	text  bool
	raw   bool
	errs  []string
}

// rawBodyDirective on a function declares that it streams the body as it comes.
const rawBodyDirective = "//webcontract:raw-body"

// bodyWalker follows the request and its body from a handler to the calls that
// decode it.
type bodyWalker struct {
	f     *routeFinder
	found map[string]types.Type
	errs  map[string]bool
	stack map[funcKey]bool
	form  bool
	text  bool
	raw   bool
}

// bodyScope is the state of one function body: the variables that hold the
// request body or something read from it, what callers passed to interface
// parameters, and the decoders already used.
type bodyScope struct {
	pkg     *Package
	tainted map[types.Object]bool
	subst   map[types.Object][]types.Type
	decoded map[types.Object]bool
	raw     bool // the function declares rawBodyDirective
}

// readerFuncs return their first request-body argument in another form.
var readerFuncs = map[string]bool{
	"io.LimitReader": true, "io.NopCloser": true, "io.ReadAll": true, "bufio.NewReader": true,
	"bytes.NewReader": true, "bytes.TrimSpace": true, "encoding/json.NewDecoder": true,
	"net/http.MaxBytesReader": true,
}

// inspectFuncs look at bytes already read without decoding them.
var inspectFuncs = map[string]bool{
	"bytes.Equal": true, "bytes.HasPrefix": true, "bytes.Contains": true, "encoding/json.Valid": true,
}

// formMethods are the methods of a request that parse its body as a form.
var formMethods = map[string]bool{
	"FormFile": true, "FormValue": true, "PostFormValue": true,
	"ParseForm": true, "ParseMultipartForm": true, "MultipartReader": true,
}

// requestBodyRead lists what the functions named by a registered handler
// expression decode from the request body.
func (f *routeFinder) requestBodyRead(p *Package, handler ast.Expr) bodyRead {
	w := &bodyWalker{f: f, found: map[string]types.Type{}, errs: map[string]bool{}, stack: map[funcKey]bool{}}
	walked := false
	ast.Inspect(handler, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			walked = true
			w.walk(newBodyScope(p), x.Body)
			return false
		case *ast.Ident:
			if key, ok := funcKeyOf(p.Info.Uses[x]); ok {
				if entry, ok := f.bodies[key]; ok && !w.stack[key] {
					walked = true
					w.stack[key] = true
					w.walk(w.scopeOf(entry), entry.decl.Body)
					delete(w.stack, key)
				}
			}
		}
		return true
	})
	if !walked {
		w.errs["the handler "+types.ExprString(handler)+" is not a function the generator can open"] = true
	}
	read := bodyRead{types: sortedTypeSlice(w.found), form: w.form, text: w.text, raw: w.raw}
	for e := range w.errs {
		read.errs = append(read.errs, e)
	}
	sort.Strings(read.errs)
	return read
}

func newBodyScope(p *Package) *bodyScope {
	return &bodyScope{pkg: p, tainted: map[types.Object]bool{}, decoded: map[types.Object]bool{}}
}

func (w *bodyWalker) scopeOf(entry funcBodyEntry) *bodyScope {
	s := newBodyScope(entry.pkg)
	if entry.decl.Doc != nil {
		for _, c := range entry.decl.Doc.List {
			s.raw = s.raw || c.Text == rawBodyDirective
		}
	}
	w.raw = w.raw || s.raw
	return s
}

// walk follows one function body. Every use of the request body or of the
// request itself must be one the walker knows: anything else is a failure, so
// that a body cannot be read out of its sight.
func (w *bodyWalker) walk(s *bodyScope, body ast.Node) {
	var parents []ast.Node
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			parents = parents[:len(parents)-1]
			return true
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			w.taintAssigned(s, x.Lhs, x.Rhs)
		case *ast.ValueSpec:
			names := make([]ast.Expr, len(x.Names))
			for i, name := range x.Names {
				names[i] = name
			}
			w.taintAssigned(s, names, x.Values)
		case *ast.CallExpr:
			w.call(s, x)
		}
		if e, ok := n.(ast.Expr); ok {
			w.use(s, e, parents)
		}
		parents = append(parents, n)
		return true
	})
}

func (w *bodyWalker) taintAssigned(s *bodyScope, left, right []ast.Expr) {
	for i, rhs := range right {
		if !w.isBody(s, rhs) {
			continue
		}
		lhs := left
		if len(left) == len(right) {
			lhs = left[i : i+1]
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
		if !readerFuncs[w.qualified(s, x)] {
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

// use checks where the body or the request goes: parents ends with the node
// that holds e.
func (w *bodyWalker) use(s *bodyScope, e ast.Expr, parents []ast.Node) {
	if _, ok := e.(*ast.ParenExpr); ok || len(parents) == 0 {
		return
	}
	body := w.isBody(s, e)
	request := false
	if !body {
		tv := s.pkg.Info.Types[e]
		request = tv.IsValue() && isRequest(tv.Type)
	}
	if !body && !request {
		return
	}
	i := len(parents) - 1
	for i > 0 {
		if _, ok := parents[i].(*ast.ParenExpr); !ok {
			break
		}
		i--
	}
	if s.raw || w.knownUse(s, e, parents[i], body) {
		return
	}
	what := "the request"
	if body {
		what = "the request body"
	}
	w.fail(s, e.Pos(), what+" goes where the generator cannot follow it")
}

func (w *bodyWalker) knownUse(s *bodyScope, e ast.Expr, parent ast.Node, body bool) bool {
	switch p := parent.(type) {
	case *ast.SelectorExpr:
		if !body {
			w.form = w.form || formMethods[p.Sel.Name]
			return true
		}
		return p.Sel.Name == "Close" || p.Sel.Name == "Decode"
	case *ast.BinaryExpr:
		return p.Op == token.EQL || p.Op == token.NEQ
	case *ast.IndexExpr, *ast.SliceExpr, *ast.RangeStmt, *ast.ExprStmt:
		return body
	case *ast.AssignStmt:
		return w.keptInVariables(s, p.Lhs, e) && (body || slices.Contains(p.Lhs, e) || keepType(s, p.Lhs, p.Rhs, e))
	case *ast.ValueSpec:
		return body || p.Type == nil || isRequest(s.pkg.Info.Types[p.Type].Type)
	case *ast.CallExpr:
		return w.knownCall(s, p, body)
	}
	return false
}

// keptInVariables reports an assignment that writes e itself, or whose targets
// are plain variables or the request body.
func (w *bodyWalker) keptInVariables(s *bodyScope, left []ast.Expr, e ast.Expr) bool {
	if slices.Contains(left, e) {
		return true
	}
	return !slices.ContainsFunc(left, func(l ast.Expr) bool {
		_, plain := l.(*ast.Ident)
		return !plain && !w.isBody(s, l)
	})
}

// keepType reports that the variable receiving the request e is one of requests.
func keepType(s *bodyScope, left, right []ast.Expr, e ast.Expr) bool {
	i := slices.Index(right, e)
	if i < 0 || len(left) != len(right) {
		return false
	}
	id, ok := left[i].(*ast.Ident)
	if !ok {
		return false
	}
	obj := s.pkg.Info.Defs[id]
	if obj == nil {
		obj = s.pkg.Info.Uses[id]
	}
	return id.Name == "_" || obj != nil && isRequest(obj.Type())
}

// knownCall reports a call that may receive the body or the request.
func (w *bodyWalker) knownCall(s *bodyScope, call *ast.CallExpr, body bool) bool {
	if tv := s.pkg.Info.Types[call.Fun]; tv.IsType() {
		text := body && tv.Type.String() == "string"
		w.text = w.text || text
		return text
	}
	callee := w.f.object(s.pkg, call.Fun)
	if len(w.f.targets(callee)) > 0 {
		return true
	}
	if builtin, ok := callee.(*types.Builtin); ok {
		return builtin.Name() == "len" || builtin.Name() == "cap"
	}
	name := w.qualified(s, call)
	if !body {
		return strings.HasPrefix(name, "net/http.")
	}
	return readerFuncs[name] || inspectFuncs[name] || name == "encoding/json.Unmarshal"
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
	for _, t := range w.f.targets(w.f.object(s.pkg, call.Fun)) {
		w.follow(s, t.entry, t.fn, call)
	}
}

type callTarget struct {
	fn    types.Object
	entry funcBodyEntry
}

// targets lists the functions a call can reach: the callee itself, or every
// function the loaded packages store in the field being called.
func (f *routeFinder) targets(callee types.Object) []callTarget {
	if key, ok := funcKeyOf(callee); ok {
		if entry, known := f.bodies[key]; known {
			return []callTarget{{callee, entry}}
		}
		return nil
	}
	var out []callTarget
	for _, bound := range f.fieldFuncs[callee] {
		if bound == callee {
			continue
		}
		reached := f.targets(bound)
		if len(reached) == 0 {
			return nil
		}
		out = append(out, reached...)
	}
	return out
}

// bindField records a function stored in a struct field.
func (f *routeFinder) bindField(p *Package, field, value ast.Expr) {
	obj, ok := f.object(p, field).(*types.Var)
	if !ok || !obj.IsField() {
		return
	}
	if _, isFunc := obj.Type().Underlying().(*types.Signature); !isFunc {
		return
	}
	// A nil object stands for a value the walker cannot open: a literal, the
	// result of a call. It makes every call through the field fail.
	if tv := p.Info.Types[value]; !tv.IsNil() {
		f.fieldFuncs[obj] = append(f.fieldFuncs[obj], f.object(p, value))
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
	tainted := map[types.Object]bool{}
	receives := false
	for i, arg := range call.Args {
		body := w.isBody(s, arg)
		receives = receives || body || isRequest(s.pkg.Info.Types[arg].Type)
		if body && i < len(params) && params[i] != nil {
			tainted[params[i]] = true
		}
	}
	if !receives || w.stack[key] {
		return
	}
	next := w.scopeOf(entry)
	next.tainted = tainted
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
