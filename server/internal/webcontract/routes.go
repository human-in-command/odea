package webcontract

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"sort"
	"strings"
)

// Route is one registered route and the Go types its handler writes with a
// success status (deduplicated, sorted by their Go spelling). No type means the
// route answers something other than JSON (a file, a stream, a redirect).
type Route struct {
	Pattern    string
	Types      []types.Type
	Responses  []RouteResponse
	PathParams []RoutePathParam

	// area and handler name the package and function that serve the route; body
	// is what they read of the request body.
	area    string
	handler string
	body    bodyRead
}

// RouteResponse is one 2xx HTTP status code and the Go payload types a handler
// writes with it (deduplicated, sorted by their Go spelling).
type RouteResponse struct {
	Status int
	Types  []types.Type
}

// writerFunc names the function that encodes a response body: WriteJSON(w, status, payload).
// errorFunc names the function that writes an error envelope; it is not a reply type.
const (
	writerFunc = "WriteJSON"
	errorFunc  = "WriteError"
)

// routeFinder follows route registrations across the root httpapi package and
// its imported sub-packages to their WriteJSON calls.
type routeFinder struct {
	root      *Package
	httpxPath string
	bodies    map[funcKey]funcBodyEntry
	// defs maps a variable to the single expression it was defined with.
	defs map[types.Object]exprEntry
	// assigns records every RHS expression assigned to a variable, for status tracking.
	assigns map[types.Object][]exprEntry
	// ranges maps a range variable to its range statement and whether it is the key.
	ranges map[types.Object]rangeBinding
	// fieldFuncs lists what is stored in each struct field of function type.
	fieldFuncs map[types.Object][]types.Object
}

type funcKey struct {
	pkgPath  string
	recvType string
	name     string
}

type funcBodyEntry struct {
	pkg  *Package
	decl *ast.FuncDecl
}

type exprEntry struct {
	pkg  *Package
	expr ast.Expr
}

type rangeBinding struct {
	pkg   *Package
	over  ast.Expr
	isKey bool
}

func funcKeyOf(obj types.Object) (funcKey, bool) {
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil {
		return funcKey{}, false
	}
	var recv string
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		rt := sig.Recv().Type()
		if ptr, ok := types.Unalias(rt).(*types.Pointer); ok {
			rt = ptr.Elem()
		}
		if named, ok := types.Unalias(rt).(*types.Named); ok {
			recv = named.Obj().Name()
		}
	}
	return funcKey{pkgPath: fn.Pkg().Path(), recvType: recv, name: fn.Name()}, true
}

func calleeParamObjects(calleePkg *Package, decl *ast.FuncDecl) []types.Object {
	if decl == nil || decl.Type == nil || decl.Type.Params == nil {
		return nil
	}
	var out []types.Object
	for _, field := range decl.Type.Params.List {
		if len(field.Names) == 0 {
			out = append(out, nil)
			continue
		}
		for _, name := range field.Names {
			out = append(out, calleePkg.Info.Defs[name])
		}
	}
	return out
}

// Routes lists the routes of pkg (and its imported sub-packages) whose path
// starts with prefix, sorted by pattern. A registration whose pattern cannot
// be computed from constants is an error: a route the program cannot name
// would silently leave the contract.
func Routes(pkg *Package, prefix string) ([]Route, error) {
	pkgs, err := pkg.subpackages()
	if err != nil {
		return nil, err
	}
	httpxPath := ""
	if pkg.Types != nil {
		httpxPath = pkg.Types.Path() + "/httpx"
	}
	f := &routeFinder{
		root: pkg, httpxPath: httpxPath, bodies: map[funcKey]funcBodyEntry{},
		defs: map[types.Object]exprEntry{}, assigns: map[types.Object][]exprEntry{},
		ranges: map[types.Object]rangeBinding{}, fieldFuncs: map[types.Object][]types.Object{},
	}
	f.indexAll(pkgs)
	var routes []Route
	var unresolved []string
	var unresolvedStatus []string
	for _, p := range pkgs {
		for _, file := range p.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || !f.isRegistration(p, call) {
					return true
				}
				patterns := f.patterns(p, call.Args[0])
				if patterns == nil {
					unresolved = append(unresolved, p.Fset.Position(call.Pos()).String())
					return true
				}
				for _, pattern := range patterns {
					if routePath(pattern) == prefix || strings.HasPrefix(routePath(pattern), prefix+"/") {
						allTypes, responses, errMsg := f.handlerResponses(p, pattern, call.Args[1])
						if errMsg != "" {
							unresolvedStatus = append(unresolvedStatus, errMsg)
						}
						area, handler := f.handlerArea(p, call.Args[1])
						routes = append(routes, Route{
							area:       area,
							handler:    handler,
							body:       f.requestBodyRead(p, call.Args[1]),
							Pattern:    pattern,
							Types:      allTypes,
							Responses:  responses,
							PathParams: f.handlerPathParams(p, pattern, call.Args[1]),
						})
					}
				}
				return true
			})
		}
	}
	if len(unresolved) > 0 {
		return nil, fmt.Errorf("route pattern not computable from constants at %s", strings.Join(unresolved, ", "))
	}
	if len(unresolvedStatus) > 0 {
		sort.Strings(unresolvedStatus)
		return nil, fmt.Errorf("2xx status code not computable from constants:\n  %s", strings.Join(unresolvedStatus, "\n  "))
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].Pattern < routes[j].Pattern })
	return routes, nil
}

// routePath is the path of a "METHOD /path" pattern.
func routePath(pattern string) string {
	if _, path, ok := strings.Cut(pattern, " "); ok {
		return path
	}
	return pattern
}

// indexAll records every function body, every variable defined by a single
// expression and every range variable across all scanned packages, so a pattern
// built from variables expands to each constant value they can hold.
func (f *routeFinder) indexAll(pkgs []*Package) {
	for _, p := range pkgs {
		for _, file := range p.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				f.indexNode(p, n)
				return true
			})
		}
	}
}

func (f *routeFinder) indexNode(p *Package, n ast.Node) {
	switch x := n.(type) {
	case *ast.FuncDecl:
		if x.Body != nil {
			if key, ok := funcKeyOf(p.Info.Defs[x.Name]); ok {
				f.bodies[key] = funcBodyEntry{pkg: p, decl: x}
			}
		}
	case *ast.KeyValueExpr:
		f.bindField(p, x.Key, x.Value)
	case *ast.AssignStmt:
		if len(x.Lhs) == len(x.Rhs) {
			for i, lhs := range x.Lhs {
				f.bindField(p, lhs, x.Rhs[i])
				f.define(p, lhs, x.Rhs[i])
			}
		}
	case *ast.ValueSpec:
		if len(x.Names) == len(x.Values) {
			for i, name := range x.Names {
				f.define(p, name, x.Values[i])
			}
		}
	case *ast.RangeStmt:
		f.bindRange(p, x.Key, x.X, true)
		f.bindRange(p, x.Value, x.X, false)
	}
}

func (f *routeFinder) define(p *Package, lhs, rhs ast.Expr) {
	if id, ok := lhs.(*ast.Ident); ok {
		entry := exprEntry{pkg: p, expr: rhs}
		if obj := p.Info.Defs[id]; obj != nil {
			f.defs[obj] = entry
			f.assigns[obj] = append(f.assigns[obj], entry)
		} else if obj := p.Info.Uses[id]; obj != nil {
			f.assigns[obj] = append(f.assigns[obj], entry)
		}
	}
}

func (f *routeFinder) bindRange(p *Package, v, over ast.Expr, isKey bool) {
	if id, ok := v.(*ast.Ident); ok {
		if obj := p.Info.Defs[id]; obj != nil {
			f.ranges[obj] = rangeBinding{pkg: p, over: over, isKey: isKey}
		}
	}
}

// values lists the constant strings a variable can hold, nil when unknown.
func (f *routeFinder) values(obj types.Object) []string {
	if def, ok := f.defs[obj]; ok {
		return f.patterns(def.pkg, def.expr)
	}
	bind, ok := f.ranges[obj]
	if !ok {
		return nil
	}
	litPkg, lit := f.literal(bind.pkg, bind.over)
	if lit == nil {
		return nil
	}
	_, isMap := lit.Type.(*ast.MapType)
	if isMap != bind.isKey {
		return nil
	}
	values := make([]string, 0, len(lit.Elts))
	for _, elt := range lit.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			elt = kv.Key
		}
		tv := litPkg.Info.Types[elt]
		if tv.Value == nil || tv.Value.Kind() != constant.String {
			return nil
		}
		values = append(values, constant.StringVal(tv.Value))
	}
	return values
}

// literal is the composite literal an expression is, or a variable was defined with.
func (f *routeFinder) literal(p *Package, e ast.Expr) (*Package, *ast.CompositeLit) {
	switch x := e.(type) {
	case *ast.CompositeLit:
		return p, x
	case *ast.Ident:
		if def, ok := f.defs[p.Info.Uses[x]]; ok {
			return f.literal(def.pkg, def.expr)
		}
	}
	return nil, nil
}

// isRegistration reports a call to (*http.ServeMux).Handle or HandleFunc.
func (f *routeFinder) isRegistration(p *Package, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) != 2 || (sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc") {
		return false
	}
	t := p.Info.Types[sel.X].Type
	return t != nil && t.String() == "*net/http.ServeMux"
}

// patterns evaluates a pattern expression: constants, concatenations and range
// variables over constant lists. nil when the expression is not computable.
func (f *routeFinder) patterns(p *Package, e ast.Expr) []string {
	if tv := p.Info.Types[e]; tv.Value != nil && tv.Value.Kind() == constant.String {
		return []string{constant.StringVal(tv.Value)}
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return f.patterns(p, x.X)
	case *ast.Ident:
		return f.values(p.Info.Uses[x])
	case *ast.BinaryExpr:
		left, right := f.patterns(p, x.X), f.patterns(p, x.Y)
		if left == nil || right == nil {
			return nil
		}
		out := make([]string, 0, len(left)*len(right))
		for _, l := range left {
			for _, r := range right {
				out = append(out, l+r)
			}
		}
		return out
	}
	return nil
}

// handlerResponses lists the deduplicated types and per-status responses the handler writes.
func (f *routeFinder) handlerResponses(callerPkg *Package, route string, handler ast.Expr) ([]types.Type, []RouteResponse, string) {
	byStatus := map[int]map[string]types.Type{}
	var statusErr string
	if obj := f.object(callerPkg, handler); obj != nil {
		if key, ok := funcKeyOf(obj); ok {
			if entry, ok := f.bodies[key]; ok {
				f.collect(entry.pkg, route, entry.decl, nil, nil, map[funcKey]bool{key: true}, byStatus, &statusErr)
			}
		}
	}
	statuses := make([]int, 0, len(byStatus))
	for s := range byStatus {
		statuses = append(statuses, s)
	}
	sort.Ints(statuses)
	allFound := map[string]types.Type{}
	responses := make([]RouteResponse, 0, len(statuses))
	for _, s := range statuses {
		ts := sortedTypeSlice(byStatus[s])
		for k, v := range byStatus[s] {
			allFound[k] = v
		}
		responses = append(responses, RouteResponse{Status: s, Types: ts})
	}
	return sortedTypeSlice(allFound), responses, statusErr
}

func sortedTypeSlice(found map[string]types.Type) []types.Type {
	keys := make([]string, 0, len(found))
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]types.Type, 0, len(keys))
	for _, k := range keys {
		out = append(out, found[k])
	}
	return out
}

func (f *routeFinder) object(p *Package, e ast.Expr) types.Object {
	switch x := e.(type) {
	case *ast.Ident:
		return p.Info.Uses[x]
	case *ast.SelectorExpr:
		return p.Info.Uses[x.Sel]
	case *ast.ParenExpr:
		return f.object(p, x.X)
	}
	return nil
}

func (f *routeFinder) isHTTPHelper(callee types.Object, name string) bool {
	if callee == nil || callee.Pkg() == nil || callee.Name() != name {
		return false
	}
	p := callee.Pkg().Path()
	return p == f.root.Types.Path() || p == f.httpxPath
}

// collect walks one function body. subst maps an interface-typed parameter to
// the types its callers passed, so a helper such as writeOK(w, payload any)
// reports the caller's payload type rather than any. statusSubst tracks constant
// HTTP status codes passed into int parameters. stack guards recursion.
func (f *routeFinder) collect(curPkg *Package, route string, fn *ast.FuncDecl, subst map[types.Object][]types.Type, statusSubst map[types.Object][]int, stack map[funcKey]bool, byStatus map[int]map[string]types.Type, statusErr *string) {
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := f.object(curPkg, call.Fun)
		if callee == nil {
			return true
		}
		if f.isHTTPHelper(callee, errorFunc) {
			return true
		}
		if f.isHTTPHelper(callee, writerFunc) && len(call.Args) == 3 {
			f.recordWrite(curPkg, route, call, subst, statusSubst, byStatus, statusErr)
			return true
		}
		key, ok := funcKeyOf(callee)
		if !ok {
			return true
		}
		entry, ok := f.bodies[key]
		if !ok || stack[key] || !f.passesWriter(curPkg, call, subst) {
			return true
		}
		stack[key] = true
		f.collect(entry.pkg, route, entry.decl,
			f.calleeSubst(curPkg, entry.pkg, entry.decl, callee, call, subst),
			f.calleeStatusSubst(curPkg, entry.pkg, entry.decl, callee, call, statusSubst),
			stack, byStatus, statusErr)
		delete(stack, key)
		return true
	})
}

func (f *routeFinder) recordWrite(curPkg *Package, route string, call *ast.CallExpr, subst map[types.Object][]types.Type, statusSubst map[types.Object][]int, byStatus map[int]map[string]types.Type, statusErr *string) {
	statuses, ok := f.statusValues(curPkg, call.Args[1], statusSubst, map[types.Object]bool{})
	if !ok || len(statuses) == 0 {
		if *statusErr == "" {
			*statusErr = fmt.Sprintf("%s at %s", route, curPkg.Fset.Position(call.Pos()))
		}
		return
	}
	for _, status := range statuses {
		if status < 200 {
			if *statusErr == "" {
				*statusErr = fmt.Sprintf("%s: status %d at %s", route, status, curPkg.Fset.Position(call.Pos()))
			}
			continue
		}
		if status >= 300 {
			continue
		}
		if byStatus[status] == nil {
			byStatus[status] = map[string]types.Type{}
		}
		for _, t := range f.argTypes(curPkg, call.Args[2], subst) {
			byStatus[status][types.TypeString(t, nil)] = t
		}
	}
}

func (f *routeFinder) statusValues(curPkg *Package, e ast.Expr, statusSubst map[types.Object][]int, seen map[types.Object]bool) ([]int, bool) {
	e = ast.Unparen(e)
	if tv := curPkg.Info.Types[e]; tv.Value != nil {
		if s, ok := constant.Int64Val(tv.Value); ok {
			return []int{int(s)}, true
		}
		return nil, false
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil, false
	}
	obj := curPkg.Info.Uses[id]
	if obj == nil {
		return nil, false
	}
	if ss, ok := statusSubst[obj]; ok {
		return ss, true
	}
	if seen[obj] {
		return nil, false
	}
	seen[obj] = true
	defer delete(seen, obj)
	rhsList := f.assigns[obj]
	if len(rhsList) == 0 {
		return nil, false
	}
	var out []int
	for _, rhs := range rhsList {
		vals, ok := f.statusValues(rhs.pkg, rhs.expr, statusSubst, seen)
		if !ok {
			return nil, false
		}
		out = append(out, vals...)
	}
	return out, len(out) > 0
}

func (f *routeFinder) calleeStatusSubst(callerPkg, calleePkg *Package, decl *ast.FuncDecl, callee types.Object, call *ast.CallExpr, statusSubst map[types.Object][]int) map[types.Object][]int {
	sig, ok := callee.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return nil
	}
	paramObjs := calleeParamObjects(calleePkg, decl)
	next := map[types.Object][]int{}
	for i := 0; i < sig.Params().Len() && i < len(call.Args) && i < len(paramObjs); i++ {
		if paramObjs[i] == nil {
			continue
		}
		param := sig.Params().At(i)
		if b, ok := types.Unalias(param.Type()).(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
			if vals, ok := f.statusValues(callerPkg, call.Args[i], statusSubst, map[types.Object]bool{}); ok {
				next[paramObjs[i]] = vals
			}
		}
	}
	return next
}

// argTypes is the static type of an argument, or what its callers passed when it
// is an interface-typed parameter of the current helper.
func (f *routeFinder) argTypes(curPkg *Package, arg ast.Expr, subst map[types.Object][]types.Type) []types.Type {
	if id, ok := arg.(*ast.Ident); ok {
		if ts, ok := subst[curPkg.Info.Uses[id]]; ok {
			return ts
		}
	}
	if t := curPkg.Info.Types[arg].Type; t != nil {
		return []types.Type{t}
	}
	return nil
}

func (f *routeFinder) passesWriter(curPkg *Package, call *ast.CallExpr, subst map[types.Object][]types.Type) bool {
	for _, arg := range call.Args {
		for _, t := range f.argTypes(curPkg, arg, subst) {
			if t.String() == "net/http.ResponseWriter" {
				return true
			}
		}
	}
	return false
}

func (f *routeFinder) calleeSubst(callerPkg, calleePkg *Package, decl *ast.FuncDecl, callee types.Object, call *ast.CallExpr, subst map[types.Object][]types.Type) map[types.Object][]types.Type {
	sig, ok := callee.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return nil
	}
	paramObjs := calleeParamObjects(calleePkg, decl)
	next := map[types.Object][]types.Type{}
	for i := 0; i < sig.Params().Len() && i < len(call.Args) && i < len(paramObjs); i++ {
		if paramObjs[i] == nil {
			continue
		}
		param := sig.Params().At(i)
		if types.IsInterface(param.Type()) {
			next[paramObjs[i]] = f.argTypes(callerPkg, call.Args[i], subst)
		}
	}
	return next
}
