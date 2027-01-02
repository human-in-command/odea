package webcontract

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

type commentIndex struct {
	root      *Package
	indexed   map[*Package]bool
	typeDocs  map[types.Object]string
	fieldDocs map[types.Object]string
}

func newCommentIndex(root *Package) *commentIndex {
	ci := &commentIndex{
		root:      root,
		indexed:   map[*Package]bool{},
		typeDocs:  map[types.Object]string{},
		fieldDocs: map[types.Object]string{},
	}
	ci.indexPkg(root)
	return ci
}

func (ci *commentIndex) ensure(pkg *types.Package) {
	if pkg == nil || ci.root == nil {
		return
	}
	p, err := ci.root.packageFor(pkg)
	if err != nil {
		return
	}
	ci.indexPkg(p)
}

func (ci *commentIndex) indexPkg(p *Package) {
	if p == nil || ci.indexed[p] {
		return
	}
	ci.indexed[p] = true
	for _, file := range p.Files {
		ci.indexTypeDocs(p, file)
	}
	indexStructFieldDocs(p, p.Files, ci.fieldDocs, func(field *ast.Field) string {
		return cleanDocComment(field.Doc, field.Comment)
	})
}

func (ci *commentIndex) indexTypeDocs(p *Package, file *ast.File) {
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
			cg := ts.Doc
			if cg == nil && len(gd.Specs) == 1 {
				cg = gd.Doc
			}
			if text := cleanDocComment(cg); text != "" {
				if obj := p.Info.Defs[ts.Name]; obj != nil {
					ci.typeDocs[obj] = text
				}
			}
		}
	}
}

func indexStructFieldDocs(p *Package, files []*ast.File, out map[types.Object]string, format func(*ast.Field) string) {
	if p == nil || p.Info == nil {
		return
	}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok || st.Fields == nil {
				return true
			}
			for _, field := range st.Fields.List {
				if text := format(field); text != "" {
					recordFieldDoc(p.Info, field, text, out)
				}
			}
			return true
		})
	}
}

func recordFieldDoc(info *types.Info, field *ast.Field, text string, out map[types.Object]string) {
	if len(field.Names) == 0 {
		if id := embeddedFieldIdent(field.Type); id != nil {
			if obj := info.Defs[id]; obj != nil {
				out[obj] = text
			}
		}
		return
	}
	for _, name := range field.Names {
		if obj := info.Defs[name]; obj != nil {
			out[obj] = text
		}
	}
}

func embeddedFieldIdent(expr ast.Expr) *ast.Ident {
	for {
		switch e := expr.(type) {
		case *ast.Ident:
			return e
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.SelectorExpr:
			return e.Sel
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		default:
			return nil
		}
	}
}

func (ci *commentIndex) typeDoc(obj *types.TypeName) string {
	if obj == nil {
		return ""
	}
	ci.ensure(obj.Pkg())
	return ci.typeDocs[obj]
}

func (ci *commentIndex) fieldDoc(obj types.Object) string {
	if obj == nil {
		return ""
	}
	if v, ok := obj.(*types.Var); ok {
		obj = ci.sourceField(v)
	}
	ci.ensure(obj.Pkg())
	return ci.fieldDocs[obj]
}

// sourceField is v as its own package declares it in source: a field of an
// imported package comes from export data, which carries no comment.
func (ci *commentIndex) sourceField(v *types.Var) *types.Var {
	if v.Pkg() == nil || ci.root == nil || v.Pkg() == ci.root.Types {
		return v
	}
	source, err := ci.root.packageFor(v.Pkg())
	if err != nil {
		return v
	}
	for _, name := range v.Pkg().Scope().Names() {
		exported, ok := v.Pkg().Scope().Lookup(name).Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := range exported.NumFields() {
			if exported.Field(i) != v {
				continue
			}
			if obj := source.Types.Scope().Lookup(name); obj != nil {
				if st, ok := obj.Type().Underlying().(*types.Struct); ok && i < st.NumFields() {
					return st.Field(i)
				}
			}
		}
	}
	return v
}

func cleanDocComment(groups ...*ast.CommentGroup) string {
	var parts []string
	for _, cg := range groups {
		if cg == nil {
			continue
		}
		for _, c := range cg.List {
			if after, ok := strings.CutPrefix(c.Text, "//"); ok {
				if isAttachedDirective(after) {
					continue
				}
				trimmed := strings.TrimSpace(after)
				if trimmed == "" || isRepoDirective(trimmed) {
					continue
				}
				parts = append(parts, trimmed)
				continue
			}
			for _, line := range strings.Split((&ast.CommentGroup{List: []*ast.Comment{c}}).Text(), "\n") {
				trimmed := strings.TrimSpace(line)
				if trimmed == "" || isRepoDirective(trimmed) {
					continue
				}
				parts = append(parts, trimmed)
			}
		}
	}
	return strings.Join(parts, " ")
}

func isAttachedDirective(afterSlashes string) bool {
	if afterSlashes == "" || afterSlashes[0] == ' ' || afterSlashes[0] == '\t' {
		return false
	}
	return (afterSlashes[0] >= 'a' && afterSlashes[0] <= 'z') || (afterSlashes[0] >= 'A' && afterSlashes[0] <= 'Z')
}

func isRepoDirective(line string) bool {
	lower := strings.ToLower(line)
	return strings.HasPrefix(lower, "exception:") ||
		strings.HasPrefix(lower, "null:") ||
		strings.HasPrefix(lower, "odea-webcontract:") ||
		strings.HasPrefix(lower, "typecheck-ceiling:")
}
