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

// routeFinder follows route registrations of one package to its WriteJSON calls.
type routeFinder struct {
	pkg    *Package
	bodies map[types.Object]*ast.FuncDecl
	// defs maps a variable to the single expression it was defined with.
	defs map[types.Object]ast.Expr
	// assigns records every RHS expression assigned to a variable, for status tracking.
	assigns map[types.Object][]ast.Expr
	// ranges maps a range variable to its range statement and whether it is the key.
	ranges map[types.Object]rangeBinding
}

type rangeBinding struct {
	over  ast.Expr
	isKey bool
}

// Routes lists the routes of pkg whose path starts with prefix, sorted by pattern.
// A registration whose pattern cannot be computed from constants is an error: a
// route the program cannot name would silently leave the contract.
func Routes(pkg *Package, prefix string) ([]Route, error) {
	f := &routeFinder{
		pkg: pkg, bodies: map[types.Object]*ast.FuncDecl{},
		defs: map[types.Object]ast.Expr{}, assigns: map[types.Object][]ast.Expr{},
		ranges: map[types.Object]rangeBinding{},
	}
	f.index()
	var routes []Route
	var unresolved []string
	var unresolvedStatus []string
	for _, file := range pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !f.isRegistration(call) {
				return true
			}
			patterns := f.patterns(call.Args[0])
			if patterns == nil {
				unresolved = append(unresolved, pkg.Fset.Position(call.Pos()).String())
				return true
			}
			for _, pattern := range patterns {
				if routePath(pattern) == prefix || strings.HasPrefix(routePath(pattern), prefix+"/") {
					allTypes, responses, errMsg := f.handlerResponses(pattern, call.Args[1])
					if errMsg != "" {
						unresolvedStatus = append(unresolvedStatus, errMsg)
					}
					routes = append(routes, Route{
						Pattern:    pattern,
						Types:      allTypes,
						Responses:  responses,
						PathParams: f.handlerPathParams(pattern, call.Args[1]),
					})
				}
			}
			return true
		})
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

// index records every function body, every variable defined by a single
// expression and every range variable, so a pattern built from variables
// expands to each constant value they can hold.
func (f *routeFinder) index() {
	for _, file := range f.pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			f.indexNode(n)
			return true
		})
	}
}

func (f *routeFinder) indexNode(n ast.Node) {
	switch x := n.(type) {
	case *ast.FuncDecl:
		if x.Body != nil {
			f.bodies[f.pkg.Info.Defs[x.Name]] = x
		}
	case *ast.AssignStmt:
		if len(x.Lhs) == len(x.Rhs) {
			for i, lhs := range x.Lhs {
				f.define(lhs, x.Rhs[i])
			}
		}
	case *ast.ValueSpec:
		if len(x.Names) == len(x.Values) {
			for i, name := range x.Names {
				f.define(name, x.Values[i])
			}
		}
	case *ast.RangeStmt:
		f.bindRange(x.Key, x.X, true)
		f.bindRange(x.Value, x.X, false)
	}
}

func (f *routeFinder) define(lhs, rhs ast.Expr) {
	if id, ok := lhs.(*ast.Ident); ok {
		if obj := f.pkg.Info.Defs[id]; obj != nil {
			f.defs[obj] = rhs
			f.assigns[obj] = append(f.assigns[obj], rhs)
		} else if obj := f.pkg.Info.Uses[id]; obj != nil {
			f.assigns[obj] = append(f.assigns[obj], rhs)
		}
	}
}

func (f *routeFinder) bindRange(v, over ast.Expr, isKey bool) {
	if id, ok := v.(*ast.Ident); ok {
		if obj := f.pkg.Info.Defs[id]; obj != nil {
			f.ranges[obj] = rangeBinding{over: over, isKey: isKey}
		}
	}
}

// values lists the constant strings a variable can hold, nil when unknown.
func (f *routeFinder) values(obj types.Object) []string {
	if def, ok := f.defs[obj]; ok {
		return f.patterns(def)
	}
	bind, ok := f.ranges[obj]
	if !ok {
		return nil
	}
	lit := f.literal(bind.over)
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
		tv := f.pkg.Info.Types[elt]
		if tv.Value == nil || tv.Value.Kind() != constant.String {
			return nil
		}
		values = append(values, constant.StringVal(tv.Value))
	}
	return values
}

// literal is the composite literal an expression is, or a variable was defined with.
func (f *routeFinder) literal(e ast.Expr) *ast.CompositeLit {
	switch x := e.(type) {
	case *ast.CompositeLit:
		return x
	case *ast.Ident:
		if def, ok := f.defs[f.pkg.Info.Uses[x]]; ok {
			return f.literal(def)
		}
	}
	return nil
}

// isRegistration reports a call to (*http.ServeMux).Handle or HandleFunc.
func (f *routeFinder) isRegistration(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) != 2 || (sel.Sel.Name != "Handle" && sel.Sel.Name != "HandleFunc") {
		return false
	}
	t := f.pkg.Info.Types[sel.X].Type
	return t != nil && t.String() == "*net/http.ServeMux"
}

// patterns evaluates a pattern expression: constants, concatenations and range
// variables over constant lists. nil means the expression is not computable.
func (f *routeFinder) patterns(e ast.Expr) []string {
	if tv := f.pkg.Info.Types[e]; tv.Value != nil && tv.Value.Kind() == constant.String {
		return []string{constant.StringVal(tv.Value)}
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return f.patterns(x.X)
	case *ast.Ident:
		return f.values(f.pkg.Info.Uses[x])
	case *ast.BinaryExpr:
		left, right := f.patterns(x.X), f.patterns(x.Y)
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
func (f *routeFinder) handlerResponses(route string, handler ast.Expr) ([]types.Type, []RouteResponse, string) {
	byStatus := map[int]map[string]types.Type{}
	var statusErr string
	if obj := f.object(handler); obj != nil && f.bodies[obj] != nil {
		f.collect(route, f.bodies[obj], nil, nil, map[types.Object]bool{obj: true}, byStatus, &statusErr)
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

func (f *routeFinder) object(e ast.Expr) types.Object {
	switch x := e.(type) {
	case *ast.Ident:
		return f.pkg.Info.Uses[x]
	case *ast.SelectorExpr:
		return f.pkg.Info.Uses[x.Sel]
	case *ast.ParenExpr:
		return f.object(x.X)
	}
	return nil
}

// collect walks one function body. subst maps an interface-typed parameter to
// the types its callers passed, so a helper such as writeOK(w, payload any)
// reports the caller's payload type rather than any. statusSubst tracks constant
// HTTP status codes passed into int parameters. stack guards recursion.
func (f *routeFinder) collect(route string, fn *ast.FuncDecl, subst map[types.Object][]types.Type, statusSubst map[types.Object][]int, stack map[types.Object]bool, byStatus map[int]map[string]types.Type, statusErr *string) {
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := f.object(call.Fun)
		if callee == nil {
			return true
		}
		if callee.Pkg() == f.pkg.Types && callee.Name() == errorFunc {
			return true
		}
		if callee.Pkg() == f.pkg.Types && callee.Name() == writerFunc && len(call.Args) == 3 {
			f.recordWrite(route, call, subst, statusSubst, byStatus, statusErr)
			return true
		}
		body := f.bodies[callee]
		if body == nil || stack[callee] || !f.passesWriter(call, subst) {
			return true
		}
		stack[callee] = true
		f.collect(route, body, f.calleeSubst(callee, call, subst), f.calleeStatusSubst(callee, call, statusSubst), stack, byStatus, statusErr)
		delete(stack, callee)
		return true
	})
}

func (f *routeFinder) recordWrite(route string, call *ast.CallExpr, subst map[types.Object][]types.Type, statusSubst map[types.Object][]int, byStatus map[int]map[string]types.Type, statusErr *string) {
	statuses, ok := f.statusValues(call.Args[1], statusSubst, map[types.Object]bool{})
	if !ok || len(statuses) == 0 {
		if *statusErr == "" {
			*statusErr = fmt.Sprintf("%s at %s", route, f.pkg.Fset.Position(call.Pos()))
		}
		return
	}
	for _, status := range statuses {
		if status < 200 {
			if *statusErr == "" {
				*statusErr = fmt.Sprintf("%s: status %d at %s", route, status, f.pkg.Fset.Position(call.Pos()))
			}
			continue
		}
		if status >= 300 {
			continue
		}
		if byStatus[status] == nil {
			byStatus[status] = map[string]types.Type{}
		}
		for _, t := range f.argTypes(call.Args[2], subst) {
			byStatus[status][types.TypeString(t, nil)] = t
		}
	}
}

func (f *routeFinder) statusValues(e ast.Expr, statusSubst map[types.Object][]int, seen map[types.Object]bool) ([]int, bool) {
	e = ast.Unparen(e)
	if tv := f.pkg.Info.Types[e]; tv.Value != nil {
		if s, ok := constant.Int64Val(tv.Value); ok {
			return []int{int(s)}, true
		}
		return nil, false
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil, false
	}
	obj := f.pkg.Info.Uses[id]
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
		vals, ok := f.statusValues(rhs, statusSubst, seen)
		if !ok {
			return nil, false
		}
		out = append(out, vals...)
	}
	return out, len(out) > 0
}

func (f *routeFinder) calleeStatusSubst(callee types.Object, call *ast.CallExpr, statusSubst map[types.Object][]int) map[types.Object][]int {
	sig, ok := callee.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return nil
	}
	next := map[types.Object][]int{}
	for i := 0; i < sig.Params().Len() && i < len(call.Args); i++ {
		param := sig.Params().At(i)
		if b, ok := types.Unalias(param.Type()).(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
			if vals, ok := f.statusValues(call.Args[i], statusSubst, map[types.Object]bool{}); ok {
				next[param] = vals
			}
		}
	}
	return next
}

// argTypes is the static type of an argument, or what its callers passed when it
// is an interface-typed parameter of the current helper.
func (f *routeFinder) argTypes(arg ast.Expr, subst map[types.Object][]types.Type) []types.Type {
	if id, ok := arg.(*ast.Ident); ok {
		if ts, ok := subst[f.pkg.Info.Uses[id]]; ok {
			return ts
		}
	}
	if t := f.pkg.Info.Types[arg].Type; t != nil {
		return []types.Type{t}
	}
	return nil
}

func (f *routeFinder) passesWriter(call *ast.CallExpr, subst map[types.Object][]types.Type) bool {
	for _, arg := range call.Args {
		for _, t := range f.argTypes(arg, subst) {
			if t.String() == "net/http.ResponseWriter" {
				return true
			}
		}
	}
	return false
}

func (f *routeFinder) calleeSubst(callee types.Object, call *ast.CallExpr, subst map[types.Object][]types.Type) map[types.Object][]types.Type {
	sig, ok := callee.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return nil
	}
	next := map[types.Object][]types.Type{}
	for i := 0; i < sig.Params().Len() && i < len(call.Args); i++ {
		param := sig.Params().At(i)
		if types.IsInterface(param.Type()) {
			next[param] = f.argTypes(call.Args[i], subst)
		}
	}
	return next
}
