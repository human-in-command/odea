package webcontract

import yaml "go.yaml.in/yaml/v3"

func strNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

func singleQuotedStrNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.SingleQuotedStyle, Value: v}
}

func boolNode(v bool) *yaml.Node {
	val := "false"
	if v {
		val = "true"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: val}
}

func emptySchemaNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
}

func nullTypeNode() *yaml.Node {
	return mappingNode("type", singleQuotedStrNode("null"))
}

func refNode(name string) *yaml.Node {
	return mappingNode("$ref", strNode("#/components/schemas/"+name))
}

func sequenceNode(items ...*yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.SequenceNode, Content: items}
}

func mappingNode(kv ...any) *yaml.Node {
	content := make([]*yaml.Node, 0, len(kv))
	for i := 0; i+1 < len(kv); i += 2 {
		key := kv[i].(string)
		val := kv[i+1].(*yaml.Node)
		content = append(content, strNode(key), val)
	}
	return &yaml.Node{Kind: yaml.MappingNode, Content: content}
}

func mapLookup(m *yaml.Node, key string) (*yaml.Node, bool) {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil, false
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1], true
		}
	}
	return nil, false
}

func ensureMappingKey(m *yaml.Node, key string) *yaml.Node {
	if existing, ok := mapLookup(m, key); ok && existing.Kind == yaml.MappingNode {
		return existing
	}
	child := &yaml.Node{Kind: yaml.MappingNode}
	m.Content = append(m.Content, strNode(key), child)
	return child
}

func insertMappingPairAt(m *yaml.Node, idx int, key, val *yaml.Node) {
	if idx < 0 || idx > len(m.Content) {
		m.Content = append(m.Content, key, val)
		return
	}
	m.Content = append(m.Content, nil, nil)
	copy(m.Content[idx+2:], m.Content[idx:])
	m.Content[idx] = key
	m.Content[idx+1] = val
}

func cloneNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	cp := *n
	if len(n.Content) > 0 {
		cp.Content = make([]*yaml.Node, len(n.Content))
		for i, c := range n.Content {
			cp.Content[i] = cloneNode(c)
		}
	}
	return &cp
}
