package webcontract

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

// RoutePathParam is one {name} segment of a route pattern and the OpenAPI
// scalar type ("integer", "string", or "" when unread/unknown) inferred from
// how the handler parses r.PathValue(name).
type RoutePathParam struct {
	Name string
	Type string
}

// patternParamNames extracts the {name} segments of path in order.
func patternParamNames(path string) []string {
	var out []string
	for i := 0; i < len(path); i++ {
		if path[i] != '{' {
			continue
		}
		end := strings.IndexByte(path[i:], '}')
		if end < 0 {
			break
		}
		name := strings.TrimSuffix(path[i+1:i+end], "...")
		if name != "" {
			out = append(out, name)
		}
		i += end
	}
	return out
}

func (f *routeFinder) handlerPathParams(callerPkg *Package, pattern string, handler ast.Expr) []RoutePathParam {
	names := patternParamNames(routePath(pattern))
	if len(names) == 0 {
		return nil
	}
	kinds := map[string]string{} // "string" overrides "integer" when both usages exist
	if obj := f.object(callerPkg, handler); obj != nil {
		if key, ok := funcKeyOf(obj); ok {
			if entry, ok := f.bodies[key]; ok {
				f.collectPathParams(entry.pkg, entry.decl, nil, map[funcKey]bool{key: true}, kinds)
			}
		}
	}
	out := make([]RoutePathParam, len(names))
	for i, name := range names {
		out[i] = RoutePathParam{Name: name, Type: kinds[name]}
	}
	return out
}

func (f *routeFinder) collectPathParams(curPkg *Package, fn *ast.FuncDecl, strSubst map[types.Object][]string, stack map[funcKey]bool, kinds map[string]string) {
	if fn.Body == nil {
		return
	}
	varUsage := collectVarPathValueUsage(curPkg, fn.Body)
	handledCalls := map[*ast.CallExpr]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			f.recordPathAssign(curPkg, node, strSubst, varUsage, handledCalls, kinds)
		case *ast.CallExpr:
			f.recordPathCall(curPkg, node, fn.Body, strSubst, stack, handledCalls, kinds)
		}
		return true
	})
}

func (f *routeFinder) recordPathAssign(curPkg *Package, stmt *ast.AssignStmt, strSubst map[types.Object][]string, varUsage map[types.Object]string, handledCalls map[*ast.CallExpr]bool, kinds map[string]string) {
	if len(stmt.Lhs) != len(stmt.Rhs) {
		return
	}
	for i, rhs := range stmt.Rhs {
		pvCall := unwrapPathValueCall(rhs)
		if pvCall == nil {
			continue
		}
		id, ok := stmt.Lhs[i].(*ast.Ident)
		if !ok {
			continue
		}
		obj := assignedIdentObject(curPkg, id)
		if obj == nil {
			continue
		}
		handledCalls[pvCall] = true
		kind := varUsage[obj]
		if kind == "" {
			kind = "string"
		}
		for _, paramName := range f.evalStringArg(curPkg, pvCall.Args[0], strSubst) {
			mergeParamKind(kinds, paramName, kind)
		}
	}
}

func (f *routeFinder) recordPathCall(curPkg *Package, call *ast.CallExpr, body *ast.BlockStmt, strSubst map[types.Object][]string, stack map[funcKey]bool, handledCalls map[*ast.CallExpr]bool, kinds map[string]string) {
	if isPathValueCall(call) {
		if handledCalls[call] {
			return
		}
		kind := directCallParamKind(body, call)
		for _, paramName := range f.evalStringArg(curPkg, call.Args[0], strSubst) {
			mergeParamKind(kinds, paramName, kind)
		}
		return
	}
	callee := f.object(curPkg, call.Fun)
	if callee == nil {
		return
	}
	key, ok := funcKeyOf(callee)
	if !ok {
		return
	}
	entry, ok := f.bodies[key]
	if !ok || stack[key] || !f.passesRequestOrString(curPkg, call, strSubst) {
		return
	}
	stack[key] = true
	f.collectPathParams(entry.pkg, entry.decl, f.calleeStringSubst(curPkg, entry.pkg, entry.decl, callee, call, strSubst), stack, kinds)
	delete(stack, key)
}

func (f *routeFinder) evalStringArg(curPkg *Package, arg ast.Expr, strSubst map[types.Object][]string) []string {
	arg = ast.Unparen(arg)
	if tv := curPkg.Info.Types[arg]; tv.Value != nil && tv.Value.Kind() == constant.String {
		return []string{constant.StringVal(tv.Value)}
	}
	if id, ok := arg.(*ast.Ident); ok {
		if vals, ok := strSubst[curPkg.Info.Uses[id]]; ok {
			return vals
		}
	}
	return nil
}

func (f *routeFinder) passesRequestOrString(curPkg *Package, call *ast.CallExpr, strSubst map[types.Object][]string) bool {
	for _, arg := range call.Args {
		if t := curPkg.Info.Types[arg].Type; t != nil && t.String() == "*net/http.Request" {
			return true
		}
		if len(f.evalStringArg(curPkg, arg, strSubst)) > 0 {
			return true
		}
	}
	return false
}

func (f *routeFinder) calleeStringSubst(callerPkg, calleePkg *Package, decl *ast.FuncDecl, callee types.Object, call *ast.CallExpr, strSubst map[types.Object][]string) map[types.Object][]string {
	sig, ok := callee.Type().(*types.Signature)
	if !ok || sig.Variadic() {
		return nil
	}
	paramObjs := calleeParamObjects(calleePkg, decl)
	next := map[types.Object][]string{}
	for i := 0; i < sig.Params().Len() && i < len(call.Args) && i < len(paramObjs); i++ {
		if paramObjs[i] == nil {
			continue
		}
		param := sig.Params().At(i)
		if b, ok := types.Unalias(param.Type()).(*types.Basic); ok && b.Kind() == types.String {
			if vals := f.evalStringArg(callerPkg, call.Args[i], strSubst); len(vals) > 0 {
				next[paramObjs[i]] = vals
			}
		}
	}
	return next
}

func mergeParamKind(kinds map[string]string, name, kind string) {
	if kinds[name] == "string" {
		return
	}
	kinds[name] = kind
}

func isPathValueCall(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "PathValue" && len(call.Args) == 1
}

func unwrapPathValueCall(e ast.Expr) *ast.CallExpr {
	e = ast.Unparen(e)
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return nil
	}
	if isPathValueCall(call) {
		return call
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "TrimSpace" && len(call.Args) == 1 {
		return unwrapPathValueCall(call.Args[0])
	}
	return nil
}

// collectVarPathValueUsage inspects how local variables holding a PathValue are
// used: if every non-emptiness-check use is an integer parser, the variable is
// "integer"; otherwise "string".
func collectVarPathValueUsage(pkg *Package, body *ast.BlockStmt) map[types.Object]string {
	assigned := collectAssignedPathVars(pkg, body)
	usage := map[types.Object]string{}
	if len(assigned) == 0 {
		return usage
	}
	var inspect func(n, parent, grand ast.Node)
	inspect = func(n, parent, grand ast.Node) {
		if id, ok := n.(*ast.Ident); ok {
			if obj := pkg.Info.Uses[id]; assigned[obj] && usage[obj] != "string" {
				if kind := classifyIdentUse(parent, grand); kind != "" {
					usage[obj] = kind
				}
			}
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == n || child == nil {
				return true
			}
			inspect(child, n, parent)
			return false
		})
	}
	inspect(body, nil, nil)
	return usage
}

func collectAssignedPathVars(pkg *Package, body *ast.BlockStmt) map[types.Object]bool {
	assigned := map[types.Object]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		stmt, ok := n.(*ast.AssignStmt)
		if !ok || len(stmt.Lhs) != len(stmt.Rhs) {
			return true
		}
		for i, rhs := range stmt.Rhs {
			if unwrapPathValueCall(rhs) == nil {
				continue
			}
			if id, ok := stmt.Lhs[i].(*ast.Ident); ok {
				if obj := assignedIdentObject(pkg, id); obj != nil {
					assigned[obj] = true
				}
			}
		}
		return true
	})
	return assigned
}

func assignedIdentObject(pkg *Package, id *ast.Ident) types.Object {
	if obj := pkg.Info.Defs[id]; obj != nil {
		return obj
	}
	return pkg.Info.Uses[id]
}

func isEmptyComparison(n ast.Node) bool {
	b, ok := n.(*ast.BinaryExpr)
	if !ok {
		return false
	}
	if lit, ok := b.Y.(*ast.BasicLit); ok && lit.Value == `""` {
		return true
	}
	if lit, ok := b.X.(*ast.BasicLit); ok && lit.Value == `""` {
		return true
	}
	return false
}

// classifyIdentUse returns "integer" when the identifier is passed directly (or
// via strings.TrimSpace) to an integer parser, "" when it is only compared with
// "" (carrying no type signal), and "string" for all other uses.
func classifyIdentUse(parent, grand ast.Node) string {
	if isEmptyComparison(parent) {
		return ""
	}
	if p, ok := parent.(*ast.CallExpr); ok {
		if isIntegerParserCall(p) {
			return "integer"
		}
		if sel, ok := p.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "TrimSpace" {
			if isEmptyComparison(grand) {
				return ""
			}
			if gCall, ok := grand.(*ast.CallExpr); ok && isIntegerParserCall(gCall) {
				return "integer"
			}
		}
	}
	return "string"
}

func directCallParamKind(body *ast.BlockStmt, target *ast.CallExpr) string {
	kind := "string"
	var find func(n, parent, grand ast.Node)
	find = func(n, parent, grand ast.Node) {
		if n == target {
			if call, ok := parent.(*ast.CallExpr); ok && isIntegerParserCall(call) {
				kind = "integer"
				return
			}
			if call, ok := parent.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "TrimSpace" {
					if gCall, ok := grand.(*ast.CallExpr); ok && isIntegerParserCall(gCall) {
						kind = "integer"
					}
				}
			}
			return
		}
		ast.Inspect(n, func(child ast.Node) bool {
			if child == n || child == nil {
				return true
			}
			find(child, n, parent)
			return false
		})
	}
	find(body, nil, nil)
	return kind
}

func isIntegerParserCall(call *ast.CallExpr) bool {
	var name string
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		name = fn.Name
	case *ast.SelectorExpr:
		name = fn.Sel.Name
	}
	switch name {
	case "parsePositiveID", "parsePositiveInt", "ParseInt", "ParseUint", "Atoi":
		return true
	}
	return false
}
