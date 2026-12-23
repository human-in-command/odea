package webcontract

import (
	"go/types"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// value is the schema of a property's value with its constraints, null aside,
// and whether the type itself declares that null is accepted.
func (b *requestBuilder) value(field string, t types.Type, tag requestTag) (*yaml.Node, bool) {
	var node *yaml.Node
	nullable := false
	if expr, ok := tag.values["type"]; ok {
		node = b.expression(field, expr)
	} else {
		node, nullable = b.typeValue(field, t, tag)
	}
	b.constrain(field, node, tag)
	return node, nullable
}

// expression is the schema a `type=` or `items=` word spells: alternatives of
// "string", "integer", "number", "boolean", "object", "any" or "@GoType".
func (b *requestBuilder) expression(field, expr string) *yaml.Node {
	var branches []*yaml.Node
	for _, part := range strings.Split(expr, "|") {
		switch {
		case part == "any":
			branches = append(branches, emptySchemaNode())
		case part == "string" || part == "integer" || part == "number" || part == "boolean" || part == "object":
			branches = append(branches, mappingNode("type", strNode(part)))
		case strings.HasPrefix(part, "@"):
			obj, _ := b.pkg.Types.Scope().Lookup(part[1:]).(*types.TypeName)
			if obj == nil {
				obj = b.lookupType(part[1:])
			}
			if obj == nil {
				return b.fail("%s: no type %s", field, part[1:])
			}
			node, _ := b.typeValue(field, obj.Type(), requestTag{})
			branches = append(branches, node)
		default:
			return b.fail("%s: unknown type %q", field, part)
		}
	}
	if len(branches) == 1 {
		return branches[0]
	}
	return mappingNode("anyOf", sequenceNode(branches...))
}

// lookupType finds a type by name in the packages under the one being read.
func (b *requestBuilder) lookupType(name string) *types.TypeName {
	subs, err := b.pkg.subpackages()
	if err != nil {
		b.fail("%s", err)
		return nil
	}
	for _, p := range subs {
		if obj, ok := p.Types.Scope().Lookup(name).(*types.TypeName); ok {
			return obj
		}
	}
	return nil
}

func (b *requestBuilder) typeValue(field string, t types.Type, tag requestTag) (*yaml.Node, bool) {
	t = types.Unalias(t)
	if named, ok := t.(*types.Named); ok {
		if node, nullable, done := b.namedValue(field, named); done {
			return node, nullable
		}
		t = named.Underlying()
	}
	switch x := t.(type) {
	case *types.Basic:
		return b.basicValue(field, x), false
	case *types.Slice:
		if elem, ok := types.Unalias(x.Elem()).(*types.Basic); ok && elem.Kind() == types.Byte {
			return mappingNode("type", strNode("string")), false
		}
		return mappingNode("items", b.elements("[]", field, x.Elem(), tag), "type", strNode("array")), false
	case *types.Array:
		return mappingNode("items", b.elements("[]", field, x.Elem(), tag), "type", strNode("array")), false
	case *types.Map:
		values := boolNode(true)
		if !isFreeJSON(x.Elem()) {
			values = b.elements("{}", field, x.Elem(), tag)
		}
		return mappingNode("additionalProperties", values, "type", strNode("object")), false
	case *types.Struct:
		return b.object(x, b.marker(x)), false
	}
	return b.fail("%s: say what %s accepts with type=", field, t), false
}

// namedValue describes the named types that are not their underlying type: the
// ones that decode themselves, closed lists and structs.
func (b *requestBuilder) namedValue(field string, named *types.Named) (*yaml.Node, bool, bool) {
	if pkg := named.Obj().Pkg(); pkg != nil {
		switch pkg.Path() + "." + named.Obj().Name() {
		case "time.Time":
			return mappingNode("type", strNode("string")), false, true
		case "encoding/json.RawMessage", "encoding/json/jsontext.Value":
			return b.fail("%s: say what free JSON accepts with type=", field), false, true
		}
		if named.Obj().Name() == "QuotaReadCode" && lastElement(pkg.Path()) == "apiv3" {
			return refNode("QuotaReadCode"), false, true
		}
	}
	if fn := method(named, requestTypeMethod); fn != nil {
		text, ok := b.declared(fn)
		kind, rest, hasNull := strings.Cut(text, "|")
		if !ok || (hasNull && rest != "null") {
			return b.fail("%s: %s.%s must return a constant such as \"integer|null\"", field, named, requestTypeMethod), false, true
		}
		return b.expression(field, kind), hasNull, true
	}
	if implements(named, "UnmarshalJSON") {
		return b.fail("%s: %s decodes itself: declare its shape with %s() string", field, named, requestTypeMethod), false, true
	}
	if implements(named, "UnmarshalText") {
		return mappingNode("type", strNode("string")), false, true
	}
	switch u := named.Underlying().(type) {
	case *types.Struct:
		// A body written in place holds what it nests in place too.
		if b.inline {
			return b.object(u, b.marker(u)), false, true
		}
		return b.component(named, u), false, true
	case *types.Basic:
		if u.Info()&types.IsString == 0 {
			return nil, false, false
		}
		values, err := closedStringValues(b.pkg, named)
		if err != nil {
			return b.fail("%s: %s", field, err), false, true
		}
		if len(values) > 0 {
			return mappingNode("type", strNode("string"), "enum", stringSequence(values)), false, true
		}
	}
	return nil, false, false
}

func (b *requestBuilder) basicValue(field string, x *types.Basic) *yaml.Node {
	switch {
	case x.Info()&types.IsBoolean != 0:
		return mappingNode("type", strNode("boolean"))
	case x.Info()&types.IsString != 0:
		return mappingNode("type", strNode("string"))
	case x.Info()&types.IsInteger != 0:
		return mappingNode("type", strNode("integer"))
	case x.Info()&types.IsFloat != 0:
		return mappingNode("type", strNode("number"))
	}
	return b.fail("%s: no JSON encoding for %s", field, x)
}

// elements is items, its gaps named as those of an element.
func (b *requestBuilder) elements(mark, field string, elem types.Type, tag requestTag) (node *yaml.Node) {
	b.within(mark, func() { node = b.items(field, elem, tag) })
	return node
}

// items is the schema of an element of a list or a map.
func (b *requestBuilder) items(field string, elem types.Type, tag requestTag) *yaml.Node {
	var node *yaml.Node
	nullable := false
	if expr, ok := tag.values["items"]; ok {
		node = b.expression(field, expr)
	} else {
		if p, ok := types.Unalias(elem).(*types.Pointer); ok {
			elem, nullable = p.Elem(), true
		}
		node, _ = b.typeValue(field, elem, requestTag{})
	}
	bounds := requestTag{values: map[string]string{}}
	for word, limit := range map[string]string{"itemmax": "max", "itemmin": "min"} {
		if v, ok := tag.values[word]; ok {
			bounds.values[limit] = v
		}
	}
	target := node
	if branches, ok := mapLookup(node, "anyOf"); ok {
		target = branches.Content[0]
	}
	b.constrain(field, target, bounds)
	if nullable {
		return mappingNode("anyOf", sequenceNode(node, nullTypeNode()))
	}
	return node
}

// boundWords names max and min after the kind of value they limit.
var boundWords = map[string][2]string{
	"string": {"maxLength", "minLength"}, "integer": {"maximum", "minimum"}, "number": {"maximum", "minimum"},
	"array": {"maxItems", "minItems"}, "object": {"maxProperties", "minProperties"},
}

func (b *requestBuilder) constrain(field string, node *yaml.Node, tag requestTag) {
	kind := ""
	if k, ok := mapLookup(node, "type"); ok {
		kind = k.Value
	}
	for i, word := range []string{"max", "min"} {
		if text, ok := tag.values[word]; ok {
			if words, known := boundWords[kind]; known {
				appendPair(node, words[i], literalNode(text, mappingNode("type", strNode("number"))))
			} else {
				b.fail("%s: %s does not apply here", field, word)
			}
		}
	}
	if text, ok := tag.values["exclmin"]; ok {
		appendPair(node, "exclusiveMinimum", literalNode(text, mappingNode("type", strNode("number"))))
	}
	if text, ok := tag.values["enum"]; ok {
		values := stringSequence(strings.Split(text, "|"))
		if kind != "string" {
			for _, v := range values.Content {
				v.Tag = "!!int"
			}
		}
		appendPair(node, "enum", values)
	}
	if text, ok := tag.values["const"]; ok {
		appendPair(node, "const", literalNode(text, node))
	}
	for _, word := range []string{"format", "pattern"} {
		if text, ok := tag.values[word]; ok {
			appendPair(node, word, strNode(text))
		}
	}
}

func isFreeJSON(t types.Type) bool {
	t = types.Unalias(t)
	if _, ok := t.Underlying().(*types.Interface); ok {
		return true
	}
	return t.String() == "encoding/json.RawMessage" || t.String() == "encoding/json/jsontext.Value"
}

func stringSequence(values []string) *yaml.Node {
	items := make([]*yaml.Node, len(values))
	for i, v := range values {
		items[i] = strNode(v)
	}
	return sequenceNode(items...)
}
