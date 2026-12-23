package webcontract

import (
	"fmt"
	"go/types"
	"reflect"
	"strconv"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// requestTypeMethod declares the shape of a type that decodes itself:
// "string", "integer", "number", "boolean" or "object", with "|null" when null
// is accepted.
const requestTypeMethod = "OpenAPIRequestType"

// requestExamplesMethod gives the examples of a body.
const requestExamplesMethod = "OpenAPIExamples"

// requestBuilder translates the Go types handlers decode into OpenAPI request
// schemas.
type requestBuilder struct {
	pkg      *Package
	declared func(fn *types.Func) (string, bool)
	examples func(fn *types.Func) (string, bool)
	comments *commentIndex
	schemas  map[string]*yaml.Node
	gaps     []string
	// at is the path of the object being described, from the body down.
	at string

	// The route being described.
	route   string
	pattern string
	ui      bool
	// inline: the body is written in place, not as a component. bare: its
	// properties carry no title and spell null as "nullable: true".
	inline bool
	bare   bool
	errs   []string
}

func newRequestBuilder(pkg *Package) *requestBuilder {
	return &requestBuilder{
		pkg:      pkg,
		declared: declaredShapesOf(pkg, requestTypeMethod),
		examples: declaredShapesOf(pkg, requestExamplesMethod),
		comments: newCommentIndex(pkg),
		schemas:  map[string]*yaml.Node{},
	}
}

func (b *requestBuilder) fail(format string, args ...any) *yaml.Node {
	b.errs = append(b.errs, b.route+": "+fmt.Sprintf(format, args...))
	return emptySchemaNode()
}

func (b *requestBuilder) tag(raw string) requestTag {
	tag, err := parseRequestTag(raw, b.ui)
	if err != nil {
		b.fail("%s", err)
	}
	return tag
}

// marker is the tag of the `_ struct{}` field that describes st as a whole.
func (b *requestBuilder) marker(st *types.Struct) requestTag {
	for i := 0; i < st.NumFields(); i++ {
		if isMarker(st.Field(i)) {
			return b.tag(st.Tag(i))
		}
	}
	return requestTag{values: map[string]string{}}
}

func isMarker(v *types.Var) bool {
	st, ok := v.Type().(*types.Struct)
	return v.Name() == "_" && ok && st.NumFields() == 0
}

// body is the requestBody of one route whose handler decodes into t: whether it
// is required and the schema of its JSON form.
func (b *requestBuilder) body(route, path string, t types.Type) (required bool, schema *yaml.Node) {
	b.route, b.ui = route, strings.HasPrefix(path, "/api/v3/ui/")
	pattern, _, _ := strings.Cut(route, " (")
	b.pattern, b.at = pattern, ""
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false, b.fail("decodes into %s, which is not a struct", t)
	}
	marker := b.marker(st)
	b.inline = marker.has("inline")
	b.bare = b.inline
	named, isNamed := types.Unalias(t).(*types.Named)
	switch {
	case b.inline:
		schema = b.object(st, marker)
	case isNamed:
		schema = b.component(named, st)
	default:
		return false, b.fail("decodes into an anonymous struct: name it")
	}
	if marker.has("nullable") {
		schema = mappingNode("anyOf", sequenceNode(schema, nullTypeNode()), "title", strNode("Body"))
	}
	return !marker.has("optional"), schema
}

// component records the named schema of st and returns a reference to it.
func (b *requestBuilder) component(n *types.Named, st *types.Struct) *yaml.Node {
	marker := b.marker(st)
	name := marker.values["name"]
	if name == "" {
		name = upperFirst(n.Obj().Name())
	}
	before, known := b.schemas[name]
	if known && before == nil {
		return refNode(name) // being built: the type holds itself
	}
	b.schemas[name] = nil
	outer := b.bare
	b.bare = marker.has("plain")
	node := b.object(st, marker)
	b.bare = outer
	title := marker.values["title"]
	if title == "" {
		title = name
	}
	appendPair(node, "title", strNode(title))
	b.addExamples(node, n)
	if known && marshalNodeKey(before) != marshalNodeKey(node) {
		b.fail("two different request schemas are named %s: rename one with name=", name)
	}
	b.schemas[name] = node
	return refNode(name)
}

// object is the schema of a struct, without a title.
func (b *requestBuilder) object(st *types.Struct, marker requestTag) *yaml.Node {
	var props, required []*yaml.Node
	b.properties(st, &props, &required)
	node := mappingNode("properties", &yaml.Node{Kind: yaml.MappingNode, Content: props})
	if !b.inline && !marker.has("open") {
		appendPair(node, "additionalProperties", boolNode(false))
	}
	appendPair(node, "type", strNode("object"))
	if len(required) > 0 {
		appendPair(node, "required", sequenceNode(required...))
	}
	if len(props) == 0 && b.inline {
		node.Content = node.Content[2:]
	}
	return node
}

func (b *requestBuilder) properties(st *types.Struct, props, required *[]*yaml.Node) {
	for i := 0; i < st.NumFields(); i++ {
		v := st.Field(i)
		if isMarker(v) {
			continue
		}
		jsonName, _, _ := strings.Cut(reflect.StructTag(st.Tag(i)).Get("json"), ",")
		if v.Embedded() && jsonName == "" {
			if inner, _ := embeddedStruct(v.Type()); inner != nil {
				b.properties(inner, props, required)
				continue
			}
		}
		tag := b.tag(st.Tag(i))
		name := jsonName
		switch {
		case v.Name() == "_" && len(tag.values) == 0:
			continue // described on the other surface only
		case v.Name() == "_":
			// Documented and never read: the blank field only describes it.
			if name = tag.values["name"]; !tag.has("unread") || name == "" {
				b.fail("a blank field needs unread and name=")
				continue
			}
			b.gap(name, "unread")
		case !v.Exported() || jsonName == "-":
			continue
		case name == "":
			name = v.Name()
		}
		if tag.has("hidden") {
			b.gap(name, "hidden")
			continue
		}
		*props = append(*props, strNode(name), b.property(v, name, tag))
		if tag.has("required") {
			*required = append(*required, strNode(name))
		}
	}
}

// gap records a field on which the document and the server differ.
func (b *requestBuilder) gap(field, mark string) {
	b.gaps = append(b.gaps, b.pattern+" | "+strings.TrimPrefix(b.at+"."+field, ".")+" | "+mark)
}

// within describes what a field or an element holds: a gap found there is named
// by its path, so that a row of the list points at one field.
func (b *requestBuilder) within(step string, describe func()) {
	outer := b.at
	b.at += step
	describe()
	b.at = outer
}

func (b *requestBuilder) property(v *types.Var, name string, tag requestTag) *yaml.Node {
	t := types.Unalias(v.Type())
	nullable := tag.has("null")
	if p, ok := t.(*types.Pointer); ok {
		t, nullable = types.Unalias(p.Elem()), true
	}
	var value *yaml.Node
	var declaredNull bool
	step := name
	if b.at != "" {
		step = "." + name
	}
	b.within(step, func() { value, declaredNull = b.value(name, t, tag) })
	nullable = (nullable || declaredNull) && !tag.has("nonnull")
	_, isRef := mapLookup(value, "$ref")
	node := value
	switch {
	case nullable && b.bare:
		appendPair(node, "nullable", boolNode(true))
	case nullable:
		node = mappingNode("anyOf", sequenceNode(value, nullTypeNode()))
	}
	if title := tag.values["title"]; title != "-" && !b.bare && (nullable || !isRef) {
		if title == "" {
			title = fieldTitle(name)
		}
		appendPair(node, "title", strNode(title))
	}
	if text, ok := tag.values["default"]; ok {
		appendPair(node, "default", literalNode(text, value))
	}
	if tag.has("writeonly") {
		appendPair(node, "writeOnly", boolNode(true))
	}
	if desc := b.comments.fieldDoc(b.sourceField(v)); desc != "" {
		prependDescription(node, desc)
	}
	return node
}

// literalNode is a default or constant value, typed after the schema it belongs to.
func literalNode(text string, schema *yaml.Node) *yaml.Node {
	kind, _ := mapLookup(schema, "type")
	if kind == nil || kind.Value == "string" {
		return strNode(text)
	}
	tag := "!!float"
	if _, err := strconv.ParseInt(text, 10, 64); err == nil {
		tag = "!!int"
	} else if kind.Value == "boolean" {
		tag = "!!bool"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: text}
}

func appendPair(node *yaml.Node, key string, value *yaml.Node) {
	node.Content = append(node.Content, strNode(key), value)
}

// addExamples writes the examples a body gives of itself, as a JSON array.
func (b *requestBuilder) addExamples(node *yaml.Node, n *types.Named) {
	for i := 0; i < n.NumMethods(); i++ {
		if n.Method(i).Name() != requestExamplesMethod {
			continue
		}
		text, ok := b.examples(n.Method(i))
		var doc yaml.Node
		if !ok || yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) != 1 {
			b.fail("%s of %s must return a constant JSON array", requestExamplesMethod, n.Obj().Name())
			return
		}
		blockStyle(doc.Content[0])
		appendPair(node, "examples", doc.Content[0])
	}
}

// blockStyle drops the JSON style of a parsed node.
func blockStyle(node *yaml.Node) {
	node.Style = 0
	for _, child := range node.Content {
		blockStyle(child)
	}
}

// sourceField is v as its own package declares it in source: a field of an
// imported package comes from export data, which carries no comment.
func (b *requestBuilder) sourceField(v *types.Var) *types.Var {
	if v.Pkg() == nil || v.Pkg() == b.pkg.Types {
		return v
	}
	source, err := b.pkg.packageFor(v.Pkg())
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
