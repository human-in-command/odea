package webcontract

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// closedValues returns the quoted, sorted TypeScript string literals for a named
// string type n. It reads the slice returned by the type's All...() function,
// fails if n has Valid() without an All...() function, and falls back to typed
// constants only when n has neither Valid() nor All...().
func closedValues(pkg *Package, n *types.Named) ([]string, error) {
	raw, err := closedStringValues(pkg, n)
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	values := make([]string, len(raw))
	for i, s := range raw {
		escaped := strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `'`, `\'`)
		values[i] = "'" + escaped + "'"
	}
	return values, nil
}

// closedStringValues returns the unquoted, deduplicated, sorted string values
// for a named string type n using the same All...() / constants rules as closedValues.
func closedStringValues(pkg *Package, n *types.Named) ([]string, error) {
	typePkg := n.Obj().Pkg()
	if typePkg == nil {
		return nil, nil
	}
	allFn, err := findAllFunc(typePkg, n)
	if err != nil {
		return nil, err
	}
	if allFn == nil {
		if hasValidMethod(n) {
			return nil, fmt.Errorf("%s has Valid() without an All...() list", n)
		}
		return dedupeAndSort(constClosedValues(n)), nil
	}
	if pkg == nil {
		return nil, fmt.Errorf("%s: no package AST to read %s()", n, allFn.Name())
	}
	astPkg, err := pkg.packageFor(typePkg)
	if err != nil {
		return nil, fmt.Errorf("%s: load package for %s(): %w", n, allFn.Name(), err)
	}
	raw, err := readAllFuncValues(astPkg, allFn)
	if err != nil {
		return nil, fmt.Errorf("%s: read %s(): %w", n, allFn.Name(), err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("%s: %s() returned no values", n, allFn.Name())
	}
	return dedupeAndSort(raw), nil
}

func constClosedValues(n *types.Named) []string {
	pkg := n.Obj().Pkg()
	var raw []string
	for _, name := range pkg.Scope().Names() {
		c, ok := pkg.Scope().Lookup(name).(*types.Const)
		if ok && types.Identical(c.Type(), n) && c.Val().Kind() == constant.String {
			raw = append(raw, constant.StringVal(c.Val()))
		}
	}
	return raw
}

func dedupeAndSort(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	values := make([]string, 0, len(raw))
	for _, s := range raw {
		if seen[s] {
			continue
		}
		seen[s] = true
		values = append(values, s)
	}
	sort.Strings(values)
	return values
}

func hasValidMethod(n *types.Named) bool {
	fn := method(n, "Valid")
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	b, ok := types.Unalias(sig.Results().At(0).Type()).(*types.Basic)
	return ok && b.Kind() == types.Bool
}

func findAllFunc(pkg *types.Package, n *types.Named) (*types.Func, error) {
	var matches []*types.Func
	for _, name := range pkg.Scope().Names() {
		if !strings.HasPrefix(name, "All") {
			continue
		}
		fn, ok := pkg.Scope().Lookup(name).(*types.Func)
		if !ok {
			continue
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
			continue
		}
		sl, ok := types.Unalias(sig.Results().At(0).Type()).(*types.Slice)
		if ok && types.Identical(sl.Elem(), n) {
			matches = append(matches, fn)
		}
	}
	if len(matches) == 0 {
		return nil, nil
	}
	if len(matches) > 1 {
		names := make([]string, len(matches))
		for i, fn := range matches {
			names[i] = fn.Name()
		}
		sort.Strings(names)
		return nil, fmt.Errorf("%s has multiple All...() functions: %s", n, strings.Join(names, ", "))
	}
	return matches[0], nil
}

func readAllFuncValues(pkg *Package, fn *types.Func) ([]string, error) {
	fd := findFuncDecl(pkg, fn)
	if fd == nil || fd.Body == nil {
		return nil, fmt.Errorf("function body not found for %s", fn.Name())
	}
	slices := map[types.Object][]string{}
	strs := map[types.Object]string{}
	vals, returned, err := evalBlock(pkg, fd.Body.List, slices, strs)
	if err != nil {
		return nil, err
	}
	if !returned {
		return nil, fmt.Errorf("%s has no return statement", fn.Name())
	}
	return vals, nil
}

func findFuncDecl(pkg *Package, fn *types.Func) *ast.FuncDecl {
	for _, file := range pkg.Files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Recv != nil {
				continue
			}
			if fd.Name.Name == fn.Name() {
				return fd
			}
		}
	}
	return nil
}

func evalBlock(pkg *Package, stmts []ast.Stmt, slices map[types.Object][]string, strs map[types.Object]string) ([]string, bool, error) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.ReturnStmt:
			if len(s.Results) != 1 {
				return nil, false, fmt.Errorf("expected 1 return value, got %d", len(s.Results))
			}
			vals, err := evalSliceExpr(pkg, s.Results[0], slices, strs)
			return vals, true, err
		case *ast.AssignStmt:
			if err := evalAssign(pkg, s, slices, strs); err != nil {
				return nil, false, err
			}
		case *ast.ExprStmt:
			if err := evalCopyStmt(pkg, s, slices, strs); err != nil {
				return nil, false, err
			}
		case *ast.RangeStmt:
			vals, returned, err := evalRangeStmt(pkg, s, slices, strs)
			if err != nil || returned {
				return vals, returned, err
			}
		default:
			return nil, false, fmt.Errorf("unsupported statement %T in All...() function", stmt)
		}
	}
	return nil, false, nil
}

func evalAssign(pkg *Package, s *ast.AssignStmt, slices map[types.Object][]string, strs map[types.Object]string) error {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return fmt.Errorf("unsupported multi-value assignment in All...() function")
	}
	lhsObj := identObj(pkg, s.Lhs[0])
	if lhsObj == nil {
		return fmt.Errorf("unsupported assignment target %T", s.Lhs[0])
	}
	if call, ok := ast.Unparen(s.Rhs[0]).(*ast.CallExpr); ok {
		if id, ok := call.Fun.(*ast.Ident); ok && pkg.Info.Uses[id] != nil && pkg.Info.Uses[id].Pkg() == nil {
			switch id.Name {
			case "make":
				slices[lhsObj] = nil
				return nil
			case "append":
				return evalAppend(pkg, lhsObj, call, slices, strs)
			}
		}
	}
	vals, err := evalSliceExpr(pkg, s.Rhs[0], slices, strs)
	if err != nil {
		return err
	}
	slices[lhsObj] = vals
	return nil
}

func evalAppend(pkg *Package, lhsObj types.Object, call *ast.CallExpr, slices map[types.Object][]string, strs map[types.Object]string) error {
	if len(call.Args) < 2 {
		return fmt.Errorf("append with fewer than 2 arguments")
	}
	base, err := evalSliceExpr(pkg, call.Args[0], slices, strs)
	if err != nil {
		return err
	}
	out := append([]string(nil), base...)
	if call.Ellipsis.IsValid() {
		if len(call.Args) != 2 {
			return fmt.Errorf("append with ellipsis expects 2 arguments")
		}
		more, err := evalSliceExpr(pkg, call.Args[1], slices, strs)
		if err != nil {
			return err
		}
		slices[lhsObj] = append(out, more...)
		return nil
	}
	for _, arg := range call.Args[1:] {
		v, err := evalStringExpr(pkg, arg, strs)
		if err != nil {
			return err
		}
		out = append(out, v)
	}
	slices[lhsObj] = out
	return nil
}

func evalCopyStmt(pkg *Package, s *ast.ExprStmt, slices map[types.Object][]string, strs map[types.Object]string) error {
	call, ok := ast.Unparen(s.X).(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return fmt.Errorf("unsupported expression statement %T", s.X)
	}
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != "copy" {
		return fmt.Errorf("unsupported call %s in All...() function", id.Name)
	}
	dstObj := identObj(pkg, call.Args[0])
	if dstObj == nil {
		return fmt.Errorf("unsupported copy target %T", call.Args[0])
	}
	vals, err := evalSliceExpr(pkg, call.Args[1], slices, strs)
	if err != nil {
		return err
	}
	slices[dstObj] = append([]string(nil), vals...)
	return nil
}

func evalRangeStmt(pkg *Package, s *ast.RangeStmt, slices map[types.Object][]string, strs map[types.Object]string) ([]string, bool, error) {
	vals, err := evalSliceExpr(pkg, s.X, slices, strs)
	if err != nil {
		return nil, false, err
	}
	valObj := identObj(pkg, s.Value)
	for _, v := range vals {
		if valObj != nil {
			strs[valObj] = v
		}
		ret, returned, err := evalBlock(pkg, s.Body.List, slices, strs)
		if err != nil || returned {
			return ret, returned, err
		}
	}
	if valObj != nil {
		delete(strs, valObj)
	}
	return nil, false, nil
}

func evalSliceExpr(pkg *Package, expr ast.Expr, slices map[types.Object][]string, strs map[types.Object]string) ([]string, error) {
	expr = ast.Unparen(expr)
	switch e := expr.(type) {
	case *ast.CompositeLit:
		out := make([]string, 0, len(e.Elts))
		for _, elt := range e.Elts {
			v, err := evalStringExpr(pkg, elt, strs)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case *ast.Ident:
		obj := identObj(pkg, e)
		if obj == nil {
			return nil, fmt.Errorf("unresolved identifier %s", e.Name)
		}
		if vals, ok := slices[obj]; ok {
			return vals, nil
		}
		if v, ok := obj.(*types.Var); ok && v.Pkg() == pkg.Types {
			return evalPackageVarSlice(pkg, v)
		}
		return nil, fmt.Errorf("unknown slice identifier %s", e.Name)
	case *ast.CallExpr:
		if len(e.Args) != 0 {
			return nil, fmt.Errorf("unsupported call with %d arguments", len(e.Args))
		}
		fn := calledFunc(pkg, e.Fun)
		if fn == nil {
			return nil, fmt.Errorf("unresolved call in All...() function")
		}
		targetPkg, err := pkg.packageFor(fn.Pkg())
		if err != nil {
			return nil, err
		}
		return readAllFuncValues(targetPkg, fn)
	}
	return nil, fmt.Errorf("unsupported slice expression %T", expr)
}

func evalPackageVarSlice(pkg *Package, target *types.Var) ([]string, error) {
	for _, file := range pkg.Files {
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if pkg.Info.Defs[name] == target && i < len(vs.Values) {
						return evalSliceExpr(pkg, vs.Values[i], map[types.Object][]string{}, map[types.Object]string{})
					}
				}
			}
		}
	}
	return nil, fmt.Errorf("package var %s initializer not found", target.Name())
}

func evalStringExpr(pkg *Package, expr ast.Expr, strs map[types.Object]string) (string, error) {
	expr = ast.Unparen(expr)
	if tv, ok := pkg.Info.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), nil
	}
	switch e := expr.(type) {
	case *ast.Ident:
		if obj := pkg.Info.Uses[e]; obj != nil {
			if v, ok := strs[obj]; ok {
				return v, nil
			}
		}
	case *ast.CallExpr:
		if len(e.Args) == 1 {
			return evalStringExpr(pkg, e.Args[0], strs)
		}
	}
	return "", fmt.Errorf("non-constant string element %T", expr)
}

func identObj(pkg *Package, expr ast.Expr) types.Object {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok || id.Name == "_" {
		return nil
	}
	if obj := pkg.Info.Defs[id]; obj != nil {
		return obj
	}
	return pkg.Info.Uses[id]
}

func calledFunc(pkg *Package, fun ast.Expr) *types.Func {
	switch f := ast.Unparen(fun).(type) {
	case *ast.Ident:
		fn, _ := pkg.Info.Uses[f].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := pkg.Info.Uses[f.Sel].(*types.Func)
		return fn
	}
	return nil
}
