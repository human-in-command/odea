package webcontract

import (
	"go/types"
	"strings"
	"unicode"

	yaml "go.yaml.in/yaml/v3"
)

func (b *openAPISchemaBuilder) parseTSExpr(expr string) (*yaml.Node, bool) {
	return b.parseTSExprWithInnerForPkg(expr, nil, nil)
}

func (b *openAPISchemaBuilder) parseTSExprForPkg(expr string, scopePkg *types.Package) (*yaml.Node, bool) {
	return b.parseTSExprWithInnerForPkg(expr, nil, scopePkg)
}

func (b *openAPISchemaBuilder) parseTSExprWithInnerForPkg(expr string, inner *yaml.Node, scopePkg *types.Package) (*yaml.Node, bool) {
	parts := splitTopLevel(expr, '|')
	hasNull := false
	var branches []*yaml.Node
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if part == "null" {
			hasNull = true
			continue
		}
		if part == "%s" && inner != nil {
			branches = append(branches, cloneNode(inner))
			continue
		}
		node := b.parseSingleTSTypeForPkg(part, scopePkg)
		if node == nil {
			return b.fail("unsupported WebContractType expression %q", expr), false
		}
		branches = append(branches, node)
	}
	if len(branches) == 0 {
		return b.fail("empty WebContractType expression %q", expr), false
	}
	if len(branches) == 1 {
		return branches[0], hasNull
	}
	return mappingNode("oneOf", sequenceNode(branches...)), hasNull
}

func (b *openAPISchemaBuilder) parseSingleTSTypeForPkg(s string, scopePkg *types.Package) *yaml.Node {
	s = strings.TrimSpace(s)
	for strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") && balancedParens(s[1:len(s)-1]) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	if strings.HasSuffix(s, "[]") {
		elem, elemNull := b.parseTSExprForPkg(strings.TrimSuffix(s, "[]"), scopePkg)
		if elemNull {
			elem = applyNull(elem)
		}
		return mappingNode("type", strNode("array"), "items", elem)
	}
	switch s {
	case "string":
		return mappingNode("type", strNode("string"))
	case "number":
		return mappingNode("type", strNode("number"))
	case "boolean":
		return mappingNode("type", strNode("boolean"))
	case untyped:
		return emptySchemaNode()
	}
	if word, quoted := strings.CutPrefix(s, "'"); quoted {
		if word, quoted = strings.CutSuffix(word, "'"); quoted && isIdentifier(word) {
			return mappingNode("type", strNode("string"), "enum", sequenceNode(strNode(word)))
		}
		return nil
	}
	if strings.HasPrefix(s, "Record<") && strings.HasSuffix(s, ">") {
		inner := s[len("Record<") : len(s)-1]
		args := splitTopLevel(inner, ',')
		if len(args) == 2 {
			val, valNull := b.parseTSExprForPkg(args[1], scopePkg)
			if valNull {
				val = applyNull(val)
			}
			return mappingNode("type", strNode("object"), "additionalProperties", val)
		}
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		return b.parseTSTuple(s[1 : len(s)-1])
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		return b.parseTSObject(s[1 : len(s)-1])
	}
	if isIdentifier(s) {
		return b.resolveNamedTypeRef(s, scopePkg)
	}
	return nil
}

func (b *openAPISchemaBuilder) parseTSTuple(inner string) *yaml.Node {
	elts := splitTopLevel(inner, ',')
	if len(elts) == 0 {
		return mappingNode("type", strNode("array"))
	}
	var nodes []*yaml.Node
	allSame := true
	firstKey := ""
	for i, elt := range elts {
		node, nul := b.parseTSExpr(elt)
		if nul {
			node = applyNull(node)
		}
		key := marshalNodeKey(node)
		if i == 0 {
			firstKey = key
		} else if key != firstKey {
			allSame = false
		}
		nodes = append(nodes, node)
	}
	if allSame {
		return mappingNode("type", strNode("array"), "items", nodes[0])
	}
	return mappingNode("type", strNode("array"), "items", mappingNode("oneOf", sequenceNode(nodes...)))
}

func (b *openAPISchemaBuilder) parseTSObject(inner string) *yaml.Node {
	fields := splitTopLevel(inner, ';')
	var req []*yaml.Node
	var propPairs []*yaml.Node
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		k, v, ok := strings.Cut(f, ":")
		if !ok {
			return nil
		}
		k = strings.TrimSpace(k)
		optional := strings.HasSuffix(k, "?")
		k = strings.TrimSuffix(k, "?")
		valNode, valNull := b.parseTSExpr(v)
		if valNull {
			valNode = applyNull(valNode)
		}
		propPairs = append(propPairs, strNode(k), valNode)
		if !optional {
			req = append(req, strNode(k))
		}
	}
	pairs := []*yaml.Node{strNode("type"), strNode("object")}
	if len(req) > 0 {
		pairs = append(pairs, strNode("required"), sequenceNode(req...))
	}
	if len(propPairs) > 0 {
		pairs = append(pairs, strNode("properties"), &yaml.Node{Kind: yaml.MappingNode, Content: propPairs})
	}
	return &yaml.Node{Kind: yaml.MappingNode, Content: pairs}
}

func (b *openAPISchemaBuilder) resolveNamedTypeRef(tsName string, scopePkg *types.Package) *yaml.Node {
	candidates := []*types.Package{scopePkg, b.pkg.Types}
	for _, pkg := range candidates {
		if pkg == nil {
			continue
		}
		scope := pkg.Scope()
		for _, name := range scope.Names() {
			if upperFirst(name) != tsName {
				continue
			}
			tn, ok := scope.Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok {
				continue
			}
			node, nul := b.namedSchema(named, false)
			if nul {
				return applyNull(node)
			}
			return node
		}
	}
	return nil
}

func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			if depth > 0 {
				depth--
			}
		case sep:
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func balancedParens(s string) bool {
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r != '_' && !unicode.IsLetter(r) && (i == 0 || !unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}
