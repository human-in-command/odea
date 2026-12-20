package webcontract

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// openAPISchemaBuilder translates Go response types and their doc comments into
// OpenAPI 3.1 YAML schema nodes and named component schemas.
type openAPISchemaBuilder struct {
	pkg            *Package
	declared       func(fn *types.Func) (string, bool)
	nullableFields map[token.Pos]bool
	comments       *commentIndex
	schemas        map[string]*yaml.Node
	owners         map[string]string
	errs           []string
	quotaReadEnum  []string
}

func newOpenAPISchemaBuilder(pkg *Package) *openAPISchemaBuilder {
	return &openAPISchemaBuilder{
		pkg:            pkg,
		declared:       declaredShapes(pkg),
		nullableFields: nullableCommentFields(pkg),
		comments:       newCommentIndex(pkg),
		schemas:        map[string]*yaml.Node{},
		owners:         map[string]string{},
	}
}

func (b *openAPISchemaBuilder) fail(format string, args ...any) *yaml.Node {
	b.errs = append(b.errs, fmt.Sprintf(format, args...))
	return emptySchemaNode()
}

func (b *openAPISchemaBuilder) err() error {
	if len(b.errs) == 0 {
		return nil
	}
	unique := map[string]bool{}
	for _, e := range b.errs {
		unique[e] = true
	}
	lines := make([]string, 0, len(unique))
	for e := range unique {
		lines = append(lines, e)
	}
	sort.Strings(lines)
	return fmt.Errorf("unsupported response types:\n  %s", strings.Join(lines, "\n  "))
}

// responseSchema builds the OpenAPI 3.1 schema for one 2xx status response.
func (b *openAPISchemaBuilder) responseSchema(ts []types.Type) *yaml.Node {
	if len(ts) == 1 {
		node, nullable := b.typeSchema(ts[0])
		if nullable {
			return applyNull(node)
		}
		return node
	}
	hasNull := false
	seen := map[string]bool{}
	var branches []*yaml.Node
	for _, t := range ts {
		node, nullable := b.typeSchema(t)
		if nullable {
			hasNull = true
		}
		key := marshalNodeKey(node)
		if !seen[key] {
			seen[key] = true
			branches = append(branches, node)
		}
	}
	if len(branches) == 1 {
		if hasNull {
			return applyNull(branches[0])
		}
		return branches[0]
	}
	if hasNull {
		branches = append(branches, nullTypeNode())
	}
	return mappingNode("oneOf", sequenceNode(branches...))
}

func (b *openAPISchemaBuilder) typeSchema(t types.Type) (*yaml.Node, bool) {
	t = types.Unalias(t)
	nullable := false
	if p, ok := t.(*types.Pointer); ok {
		nullable = true
		t = types.Unalias(p.Elem())
	}
	if node, nul, ok := b.ownSchema(t); ok {
		return node, nullable || nul
	}
	switch x := t.(type) {
	case *types.Basic:
		return basicSchemaNode(x, b), nullable
	case *types.Slice:
		if elem, ok := types.Unalias(x.Elem()).(*types.Basic); ok && elem.Kind() == types.Byte {
			return mappingNode("type", strNode("string")), true
		}
		item, itemNull := b.typeSchema(x.Elem())
		if itemNull {
			item = applyNull(item)
		}
		return mappingNode("type", strNode("array"), "items", item), true
	case *types.Array:
		item, itemNull := b.typeSchema(x.Elem())
		if itemNull {
			item = applyNull(item)
		}
		return mappingNode("type", strNode("array"), "items", item), nullable
	case *types.Map:
		if !validMapKey(x.Key()) {
			return b.fail("%s: map key cannot encode as a JSON object key", x), true
		}
		val, valNull := b.typeSchema(x.Elem())
		if valNull {
			val = applyNull(val)
		}
		return mappingNode("type", strNode("object"), "additionalProperties", val), true
	case *types.Struct:
		return b.structNode(x, ""), nullable
	case *types.Interface:
		return emptySchemaNode(), nullable
	case *types.Named:
		return b.namedSchema(x, nullable)
	}
	return b.fail("%s: no JSON encoding", t), nullable
}

func validMapKey(key types.Type) bool {
	key = types.Unalias(key)
	b, isBasic := key.Underlying().(*types.Basic)
	return implements(key, "MarshalText") || (isBasic && b.Info()&(types.IsString|types.IsInteger) != 0)
}

func (b *openAPISchemaBuilder) ownSchema(t types.Type) (*yaml.Node, bool, bool) {
	named, ok := t.(*types.Named)
	if !ok {
		return nil, false, false
	}
	if named.Obj().Pkg() != nil {
		full := named.Obj().Pkg().Path() + "." + named.Obj().Name()
		switch full {
		case "time.Time":
			return mappingNode("type", strNode("string")), false, true
		case "encoding/json.RawMessage", "encoding/json/jsontext.Value":
			return emptySchemaNode(), false, true
		case "encoding/json.Number":
			return mappingNode("type", strNode("number")), false, true
		}
	}
	if members, isUnion := asUnion(named); isUnion {
		return b.eventUnionSchema(members), false, true
	}
	if fn := method(named, declareMethod); fn != nil {
		text, ok := b.declared(fn)
		if !ok {
			return b.fail("%s.%s must return a constant string", named, declareMethod), false, true
		}
		node, nul := b.fromWebContractType(named, text)
		return node, nul, true
	}
	if implements(named, "MarshalJSON") {
		return b.fail("%s has its own MarshalJSON: declare its shape with %s() string", named, declareMethod), false, true
	}
	if implements(named, "MarshalText") {
		return mappingNode("type", strNode("string")), false, true
	}
	return nil, false, false
}

func (b *openAPISchemaBuilder) eventUnionSchema(members []*types.Named) *yaml.Node {
	if _, exists := b.schemas["EventData"]; !exists {
		b.schemas["EventData"] = nil
		var branches []*yaml.Node
		for _, m := range members {
			name, err := claimTypeName(b.pkg.Types, m, b.owners)
			if err != nil {
				b.errs = append(b.errs, err.Error())
				continue
			}
			b.emitStructComponent(name, m)
			branches = append(branches, refNode(name))
		}
		b.schemas[unknownEventData] = mappingNode(
			"type", strNode("object"),
			"additionalProperties", boolNode(true),
		)
		branches = append(branches, refNode(unknownEventData))
		b.schemas["EventData"] = mappingNode("oneOf", sequenceNode(branches...))
	}
	return refNode("EventData")
}

func (b *openAPISchemaBuilder) fromWebContractType(named *types.Named, expr string) (*yaml.Node, bool) {
	if named.TypeArgs().Len() == 1 && strings.Contains(expr, "%s") {
		inner, innerNull := b.typeSchema(named.TypeArgs().At(0))
		if expr == "%s | null" {
			return inner, true
		}
		if innerNull {
			inner = applyNull(inner)
		}
		return b.parseTSExprWithInner(expr, inner)
	}
	return b.parseTSExpr(expr)
}

func (b *openAPISchemaBuilder) namedSchema(n *types.Named, nullable bool) (*yaml.Node, bool) {
	switch u := n.Underlying().(type) {
	case *types.Struct:
		name, err := claimTypeName(b.pkg.Types, n, b.owners)
		if err != nil {
			b.errs = append(b.errs, err.Error())
		}
		b.emitStructComponent(name, n)
		return refNode(name), nullable
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			if enumNode, ok := b.closedEnumNode(n); ok {
				return enumNode, nullable
			}
		}
	case *types.Interface:
		return b.interfaceSchema(n, u), nullable
	}
	inner, innerNull := b.typeSchema(n.Underlying())
	return inner, nullable || innerNull
}

func (b *openAPISchemaBuilder) closedEnumNode(n *types.Named) (*yaml.Node, bool) {
	values, err := closedStringValues(b.pkg, n)
	if err != nil {
		b.errs = append(b.errs, err.Error())
		return emptySchemaNode(), true
	}
	if len(values) == 0 {
		return nil, false
	}
	if n.Obj() != nil && n.Obj().Name() == "QuotaReadCode" &&
		n.Obj().Pkg() != nil && strings.HasSuffix(n.Obj().Pkg().Path(), "/apiv3") {
		b.quotaReadEnum = values
	}
	items := make([]*yaml.Node, len(values))
	for i, v := range values {
		items[i] = strNode(v)
	}
	return mappingNode("type", strNode("string"), "enum", sequenceNode(items...)), true
}

func (b *openAPISchemaBuilder) interfaceSchema(n *types.Named, iface *types.Interface) *yaml.Node {
	members := sealedInterfaceMembers(n, iface)
	if members == nil {
		return emptySchemaNode()
	}
	branches := make([]*yaml.Node, 0, len(members))
	for _, m := range members {
		node, nul := b.typeSchema(m)
		if nul {
			node = applyNull(node)
		}
		branches = append(branches, node)
	}
	return mappingNode("oneOf", sequenceNode(branches...))
}

func (b *openAPISchemaBuilder) emitStructComponent(name string, n *types.Named) {
	if _, exists := b.schemas[name]; exists {
		return
	}
	b.schemas[name] = nil
	st, _ := n.Underlying().(*types.Struct)
	desc := b.comments.typeDoc(n.Obj())
	b.schemas[name] = b.structNode(st, desc)
}

func (b *openAPISchemaBuilder) structNode(st *types.Struct, desc string) *yaml.Node {
	fields := visibleFields(st)
	propByName := make(map[string]*yaml.Node, len(fields))
	propNames := make([]string, 0, len(fields))
	var required []string
	for _, f := range fields {
		optional, prop := b.fieldPropertySchema(f)
		propByName[f.name] = prop
		propNames = append(propNames, f.name)
		if !optional {
			required = append(required, f.name)
		}
	}
	sort.Strings(propNames)
	sort.Strings(required)
	return buildObjectNode(desc, required, propNames, propByName)
}

func (b *openAPISchemaBuilder) fieldPropertySchema(f jsonField) (bool, *yaml.Node) {
	optional, nullable := keyPresence(f)
	var prop *yaml.Node
	if f.quoted && isScalar(f.typ) {
		prop = mappingNode("type", strNode("string"))
	} else {
		var fieldNull bool
		prop, fieldNull = b.typeSchema(f.typ)
		if types.IsInterface(f.typ) && b.nullableFields[f.pos] {
			nullable = true
		}
		if !f.omitZero && (!f.omitEmpty || !omitsWhenEmpty(f.typ)) {
			nullable = nullable || fieldNull
		}
	}
	if nullable {
		prop = applyNull(prop)
	}
	if fDesc := b.comments.fieldDoc(f.pos); fDesc != "" {
		prependDescription(prop, fDesc)
	}
	return optional, prop
}

func buildObjectNode(desc string, required, propNames []string, propByName map[string]*yaml.Node) *yaml.Node {
	var pairs []*yaml.Node
	if desc != "" {
		pairs = append(pairs, strNode("description"), strNode(desc))
	}
	pairs = append(pairs, strNode("type"), strNode("object"))
	if len(required) > 0 {
		reqNodes := make([]*yaml.Node, len(required))
		for i, r := range required {
			reqNodes[i] = strNode(r)
		}
		pairs = append(pairs, strNode("required"), sequenceNode(reqNodes...))
	}
	if len(propNames) > 0 {
		propPairs := make([]*yaml.Node, 0, len(propNames)*2)
		for _, name := range propNames {
			propPairs = append(propPairs, strNode(name), propByName[name])
		}
		pairs = append(pairs, strNode("properties"), &yaml.Node{Kind: yaml.MappingNode, Content: propPairs})
	}
	return &yaml.Node{Kind: yaml.MappingNode, Content: pairs}
}

func sealedInterfaceMembers(n *types.Named, iface *types.Interface) []*types.Named {
	sealed := false
	for i := 0; i < iface.NumMethods(); i++ {
		sealed = sealed || !iface.Method(i).Exported()
	}
	pkg := n.Obj().Pkg()
	if !sealed || pkg == nil {
		return nil
	}
	var out []*types.Named
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() || types.IsInterface(tn.Type()) {
			continue
		}
		if named, ok := tn.Type().(*types.Named); ok && types.Implements(types.NewPointer(tn.Type()), iface) {
			out = append(out, named)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Obj().Name() < out[j].Obj().Name() })
	return out
}

func basicSchemaNode(b *types.Basic, errSink *openAPISchemaBuilder) *yaml.Node {
	switch {
	case b.Info()&types.IsBoolean != 0:
		return mappingNode("type", strNode("boolean"))
	case b.Info()&types.IsString != 0:
		return mappingNode("type", strNode("string"))
	case b.Info()&types.IsInteger != 0:
		return mappingNode("type", strNode("integer"))
	case b.Info()&types.IsNumeric != 0 && b.Info()&types.IsComplex == 0:
		return mappingNode("type", strNode("number"))
	}
	return errSink.fail("%s: no JSON encoding", b)
}

// applyNull marks an OpenAPI 3.1 schema node as accepting JSON null.
func applyNull(node *yaml.Node) *yaml.Node {
	if node == nil || len(node.Content) == 0 {
		return node
	}
	if _, hasRef := mapLookup(node, "$ref"); hasRef {
		return mappingNode("anyOf", sequenceNode(node, nullTypeNode()))
	}
	if oneOf, hasOneOf := mapLookup(node, "oneOf"); hasOneOf && oneOf.Kind == yaml.SequenceNode {
		branches := append([]*yaml.Node{}, oneOf.Content...)
		branches = append(branches, nullTypeNode())
		return mappingNode("oneOf", sequenceNode(branches...))
	}
	if anyOf, hasAnyOf := mapLookup(node, "anyOf"); hasAnyOf && anyOf.Kind == yaml.SequenceNode {
		branches := append([]*yaml.Node{}, anyOf.Content...)
		branches = append(branches, nullTypeNode())
		return mappingNode("anyOf", sequenceNode(branches...))
	}
	out := cloneNode(node)
	for i := 0; i+1 < len(out.Content); i += 2 {
		switch out.Content[i].Value {
		case "type":
			val := out.Content[i+1]
			if val.Kind == yaml.ScalarNode {
				out.Content[i+1] = sequenceNode(strNode(val.Value), singleQuotedStrNode("null"))
			}
		case "enum":
			val := out.Content[i+1]
			if val.Kind == yaml.SequenceNode {
				val.Content = append(val.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"})
			}
		}
	}
	return out
}

func prependDescription(node *yaml.Node, desc string) {
	if node == nil || node.Kind != yaml.MappingNode || desc == "" {
		return
	}
	if existing, ok := mapLookup(node, "description"); ok {
		existing.Value = desc
		return
	}
	node.Content = append([]*yaml.Node{strNode("description"), strNode(desc)}, node.Content...)
}

func marshalNodeKey(n *yaml.Node) string {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	_ = enc.Encode(n)
	_ = enc.Close()
	return buf.String()
}

// commentIndex lazily indexes Go doc comments on types and struct fields.
type commentIndex struct {
	root      *Package
	indexed   map[*Package]bool
	typeDocs  map[types.Object]string
	fieldDocs map[token.Pos]string
}

func newCommentIndex(root *Package) *commentIndex {
	ci := &commentIndex{
		root:      root,
		indexed:   map[*Package]bool{},
		typeDocs:  map[types.Object]string{},
		fieldDocs: map[token.Pos]string{},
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
		ci.indexFieldDocs(file)
	}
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

func (ci *commentIndex) indexFieldDocs(file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		st, ok := n.(*ast.StructType)
		if !ok || st.Fields == nil {
			return true
		}
		for _, field := range st.Fields.List {
			text := cleanDocComment(field.Doc, field.Comment)
			if text == "" {
				continue
			}
			if len(field.Names) == 0 {
				ci.fieldDocs[field.Type.Pos()] = text
				continue
			}
			for _, name := range field.Names {
				ci.fieldDocs[name.Pos()] = text
			}
		}
		return true
	})
}

func (ci *commentIndex) typeDoc(obj *types.TypeName) string {
	if obj == nil {
		return ""
	}
	ci.ensure(obj.Pkg())
	return ci.typeDocs[obj]
}

func (ci *commentIndex) fieldDoc(pos token.Pos) string {
	return ci.fieldDocs[pos]
}

// cleanDocComment turns Go comment groups into a single OpenAPI description,
// stripping attached directive lines (//word...) and repo-specific markers.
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
