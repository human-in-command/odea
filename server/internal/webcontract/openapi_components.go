package webcontract

import (
	"fmt"
	"sort"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// updateComponentSchemas keeps all schemas still reachable from paths (outside
// overwritten 2xx responses), syncs QuotaReadCode if present, writes the
// generated request schemas where they stood, and appends the new ones and then
// all generated response component schemas, each sorted by name.
func updateComponentSchemas(root, pathsNode *yaml.Node, overwrittenOps map[string]bool, builder *openAPISchemaBuilder, requests map[string]*yaml.Node) error {
	comps := ensureMappingKey(root, "components")
	schemasNode := ensureMappingKey(comps, "schemas")

	existing := map[string]*yaml.Node{}
	existingOrder := make([]string, 0, len(schemasNode.Content)/2)
	for i := 0; i+1 < len(schemasNode.Content); i += 2 {
		name := schemasNode.Content[i].Value
		existing[name] = schemasNode.Content[i+1]
		existingOrder = append(existingOrder, name)
	}

	for name, schema := range requests {
		if _, ok := existing[name]; !ok {
			existing[name] = schema
			existingOrder = append(existingOrder, name)
		}
	}
	sort.Strings(existingOrder[len(schemasNode.Content)/2:])

	reachable := map[string]*yaml.Node{}
	for name, schema := range existing {
		reachable[name] = schema
	}
	for name, schema := range requests {
		reachable[name] = schema
	}
	needed := reachableSchemaRefs(pathsNode, overwrittenOps, reachable)
	var content []*yaml.Node
	for _, name := range existingOrder {
		if !needed[name] {
			continue
		}
		if _, generated := builder.schemas[name]; generated {
			return fmt.Errorf("generated schema name %q collides with kept request/error schema", name)
		}
		val := existing[name]
		if schema, ok := requests[name]; ok {
			val = orderLike(schema, val)
		}
		if name == "QuotaReadCode" && len(builder.quotaReadEnum) > 0 {
			enumItems := make([]*yaml.Node, len(builder.quotaReadEnum))
			for i, v := range builder.quotaReadEnum {
				enumItems[i] = strNode(v)
			}
			val = mappingNode("type", strNode("string"), "enum", sequenceNode(enumItems...))
		}
		content = append(content, strNode(name), val)
	}

	genNames := make([]string, 0, len(builder.schemas))
	for name := range builder.schemas {
		genNames = append(genNames, name)
	}
	sort.Strings(genNames)
	for _, name := range genNames {
		if builder.schemas[name] != nil {
			content = append(content, strNode(name), builder.schemas[name])
		}
	}
	schemasNode.Content = content
	return nil
}

func reachableSchemaRefs(pathsNode *yaml.Node, overwrittenOps map[string]bool, existing map[string]*yaml.Node) map[string]bool {
	seeds := map[string]bool{}
	collectKeptRefs(pathsNode, overwrittenOps, seeds)
	seen := map[string]bool{}
	var stack []string
	for name := range seeds {
		seen[name] = true
		stack = append(stack, name)
	}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		node := existing[cur]
		if node == nil {
			continue
		}
		next := map[string]bool{}
		collectRefs(node, next)
		for name := range next {
			if !seen[name] {
				seen[name] = true
				stack = append(stack, name)
			}
		}
	}
	return seen
}

func collectKeptRefs(pathsNode *yaml.Node, overwrittenOps map[string]bool, out map[string]bool) {
	if pathsNode == nil || pathsNode.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(pathsNode.Content); i += 2 {
		path := pathsNode.Content[i].Value
		item := pathsNode.Content[i+1]
		if item.Kind == yaml.MappingNode {
			collectPathItemKeptRefs(path, item, overwrittenOps, out)
		}
	}
}

func collectPathItemKeptRefs(path string, item *yaml.Node, overwrittenOps map[string]bool, out map[string]bool) {
	for j := 0; j+1 < len(item.Content); j += 2 {
		method := item.Content[j].Value
		op := item.Content[j+1]
		key := opKey(strings.ToUpper(method), path)
		if !overwrittenOps[key] || op.Kind != yaml.MappingNode {
			collectRefs(op, out)
			continue
		}
		collectOpKeptRefs(op, out)
	}
}

func collectOpKeptRefs(op *yaml.Node, out map[string]bool) {
	for k := 0; k+1 < len(op.Content); k += 2 {
		opField := op.Content[k].Value
		opVal := op.Content[k+1]
		if opField != "responses" || opVal.Kind != yaml.MappingNode {
			collectRefs(opVal, out)
			continue
		}
		for r := 0; r+1 < len(opVal.Content); r += 2 {
			if !strings.HasPrefix(opVal.Content[r].Value, "2") {
				collectRefs(opVal.Content[r+1], out)
			}
		}
	}
}

func collectRefs(node *yaml.Node, out map[string]bool) {
	if node == nil {
		return
	}
	switch node.Kind {
	case yaml.DocumentNode, yaml.SequenceNode:
		for _, c := range node.Content {
			collectRefs(c, out)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == "$ref" && node.Content[i+1].Kind == yaml.ScalarNode {
				ref := node.Content[i+1].Value
				if name, ok := strings.CutPrefix(ref, "#/components/schemas/"); ok {
					out[name] = true
				}
			}
			collectRefs(node.Content[i+1], out)
		}
	}
}
