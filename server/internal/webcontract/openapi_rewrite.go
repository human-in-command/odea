package webcontract

import (
	"bytes"
	"fmt"
	"sort"
	"strconv"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// RewriteOpenAPI updates the 2xx response schemas and missing Go routes of an
// OpenAPI 3.1 document from pkg's Go routes and response types, leaving
// summaries, descriptions, parameters, request bodies, non-2xx responses,
// untypable routes, and custom x-* extensions intact.
func RewriteOpenAPI(pkg *Package, prefix string, raw []byte) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse OpenAPI: %w", err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("parse OpenAPI: root must be a YAML mapping")
	}
	routes, err := Routes(pkg, prefix)
	if err != nil {
		return nil, err
	}
	builder := newOpenAPISchemaBuilder(pkg)
	routeNodes := buildRouteNodes(routes, builder)
	if err := builder.err(); err != nil {
		return nil, err
	}

	root := doc.Content[0]
	pathsNode := ensureMappingKey(root, "paths")
	overwrittenOps := applyRoutes(pathsNode, routes, routeNodes)
	if err := updateComponentSchemas(root, pathsNode, overwrittenOps, builder); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type builtRoute struct {
	key       string
	method    string
	path      string
	responses map[int]*yaml.Node
}

func buildRouteNodes(routes []Route, builder *openAPISchemaBuilder) []builtRoute {
	out := make([]builtRoute, 0, len(routes))
	for _, r := range routes {
		method, path, ok := strings.Cut(r.Pattern, " ")
		if !ok {
			method, path = "GET", r.Pattern
		}
		resps := make(map[int]*yaml.Node, len(r.Responses))
		for _, resp := range r.Responses {
			resps[resp.Status] = builder.responseSchema(resp.Types)
		}
		out = append(out, builtRoute{
			key:       opKey(method, path),
			method:    strings.ToLower(method),
			path:      path,
			responses: resps,
		})
	}
	return out
}

// applyRoutes updates existing operations in place and inserts missing Go routes
// next to their longest-prefix neighbors without re-sorting existing paths.
// It returns the set of normalized operation keys whose 2xx responses were
// written from Go types.
func applyRoutes(pathsNode *yaml.Node, routes []Route, built []builtRoute) map[string]bool {
	overwritten := map[string]bool{}
	existingOps := map[string]*yaml.Node{}
	pathNodes := map[string]*yaml.Node{}
	for i := 0; i+1 < len(pathsNode.Content); i += 2 {
		p := pathsNode.Content[i].Value
		item := pathsNode.Content[i+1]
		if item.Kind != yaml.MappingNode {
			continue
		}
		pathNodes[opKey("", p)] = item
		for _, m := range specMethods {
			if op, ok := mapLookup(item, m); ok && op.Kind == yaml.MappingNode {
				existingOps[opKey(strings.ToUpper(m), p)] = op
			}
		}
	}

	for i, br := range built {
		if op, ok := existingOps[br.key]; ok {
			if len(routes[i].Responses) > 0 {
				updateOperation2xx(op, br.responses)
				overwritten[br.key] = true
			}
			continue
		}
		newOp := buildNewOperation(br)
		if len(routes[i].Responses) > 0 {
			overwritten[br.key] = true
		}
		normPath := opKey("", br.path)
		if pathItem, ok := pathNodes[normPath]; ok {
			insertOperationInMethodOrder(pathItem, br.method, newOp)
			continue
		}
		pathItem := mappingNode(br.method, newOp)
		insertPathNearNeighbors(pathsNode, br.path, pathItem)
		pathNodes[normPath] = pathItem
	}
	return overwritten
}

func updateOperation2xx(op *yaml.Node, new2xx map[int]*yaml.Node) {
	respsNode := ensureMappingKey(op, "responses")
	prevDesc := map[string]string{}
	var fallbackDesc string
	kept := make([]*yaml.Node, 0, len(respsNode.Content))
	for i := 0; i+1 < len(respsNode.Content); i += 2 {
		code := respsNode.Content[i].Value
		val := respsNode.Content[i+1]
		if strings.HasPrefix(code, "2") {
			if d, ok := mapLookup(val, "description"); ok && d.Kind == yaml.ScalarNode {
				prevDesc[code] = d.Value
				if fallbackDesc == "" {
					fallbackDesc = d.Value
				}
			}
			continue
		}
		kept = append(kept, respsNode.Content[i], val)
	}
	if fallbackDesc == "" {
		fallbackDesc = "Successful response"
	}

	codes := sortedIntKeys(new2xx)
	updated := make([]*yaml.Node, 0, len(codes)*2+len(kept))
	for _, code := range codes {
		codeStr := strconv.Itoa(code)
		desc := prevDesc[codeStr]
		if desc == "" {
			desc = fallbackDesc
		}
		updated = append(updated, singleQuotedStrNode(codeStr), responseObjectNode(desc, new2xx[code]))
	}
	updated = append(updated, kept...)
	respsNode.Content = updated
}

func buildNewOperation(br builtRoute) *yaml.Node {
	respsPairs := []*yaml.Node{}
	if len(br.responses) == 0 {
		respsPairs = append(respsPairs, singleQuotedStrNode("200"), mappingNode("description", strNode("Successful response")))
	} else {
		for _, code := range sortedIntKeys(br.responses) {
			respsPairs = append(respsPairs,
				singleQuotedStrNode(strconv.Itoa(code)),
				responseObjectNode("Successful response", br.responses[code]),
			)
		}
	}
	return mappingNode(
		"operationId", strNode(makeOperationID(br.method, br.path)),
		"summary", strNode(""),
		"tags", sequenceNode(strNode(inferRouteTag(br.path))),
		"responses", &yaml.Node{Kind: yaml.MappingNode, Content: respsPairs},
	)
}

func responseObjectNode(desc string, schema *yaml.Node) *yaml.Node {
	return mappingNode(
		"description", strNode(desc),
		"content", mappingNode(
			"application/json", mappingNode("schema", schema),
		),
	)
}

func insertOperationInMethodOrder(pathItem *yaml.Node, method string, op *yaml.Node) {
	order := map[string]int{"get": 0, "put": 1, "post": 2, "delete": 3, "patch": 4}
	targetRank := order[method]
	insertAt := len(pathItem.Content)
	for i := 0; i+1 < len(pathItem.Content); i += 2 {
		if r, ok := order[pathItem.Content[i].Value]; ok && r > targetRank {
			insertAt = i
			break
		}
	}
	insertMappingPairAt(pathItem, insertAt, strNode(method), op)
}

// insertPathNearNeighbors inserts newPath in pathsNode right inside the
// existing block sharing the longest common segment prefix, ordered alphabetically
// within that block.
func insertPathNearNeighbors(pathsNode *yaml.Node, newPath string, item *yaml.Node) {
	bestDepth := -1
	for i := 0; i+1 < len(pathsNode.Content); i += 2 {
		if d := commonPrefixDepth(pathsNode.Content[i].Value, newPath); d > bestDepth {
			bestDepth = d
		}
	}
	insertAt := len(pathsNode.Content)
	inBestGroup := false
	for i := 0; i+1 < len(pathsNode.Content); i += 2 {
		existing := pathsNode.Content[i].Value
		if commonPrefixDepth(existing, newPath) == bestDepth {
			inBestGroup = true
			if existing > newPath {
				insertAt = i
				break
			}
			insertAt = i + 2
		} else if inBestGroup {
			break
		}
	}
	insertMappingPairAt(pathsNode, insertAt, strNode(newPath), item)
}

func commonPrefixDepth(a, b string) int {
	sa := strings.Split(strings.TrimPrefix(a, "/"), "/")
	sb := strings.Split(strings.TrimPrefix(b, "/"), "/")
	n := len(sa)
	if len(sb) < n {
		n = len(sb)
	}
	depth := 0
	for i := 0; i < n; i++ {
		if sa[i] != sb[i] {
			break
		}
		depth++
	}
	return depth
}

func makeOperationID(method, path string) string {
	trimmed := strings.TrimPrefix(path, "/api/v3/")
	var parts []string
	parts = append(parts, strings.ToLower(method))
	for _, seg := range strings.Split(trimmed, "/") {
		seg = strings.TrimPrefix(seg, "{")
		seg = strings.TrimSuffix(seg, "}")
		seg = strings.ReplaceAll(seg, "-", "_")
		seg = strings.ReplaceAll(seg, ".", "_")
		if seg != "" {
			parts = append(parts, seg)
		}
	}
	return strings.Join(parts, "_")
}

func inferRouteTag(path string) string {
	rest := strings.TrimPrefix(path, "/api/v3/")
	switch {
	case strings.HasPrefix(rest, "ui/"):
		return "interface"
	case strings.HasPrefix(rest, "connector/") || rest == "connector":
		return "clients"
	case strings.HasPrefix(rest, "admin/") || rest == "admin":
		return "operator"
	case strings.HasPrefix(rest, "gateway/") || rest == "gateway":
		return "gateway"
	case strings.HasPrefix(rest, "enroll") || strings.HasPrefix(rest, "onboarding"):
		return "machines"
	default:
		return "agents"
	}
}

// updateComponentSchemas keeps all schemas still reachable from paths (outside
// overwritten 2xx responses), syncs QuotaReadCode if present, and appends all
// generated response component schemas sorted by name.
func updateComponentSchemas(root, pathsNode *yaml.Node, overwrittenOps map[string]bool, builder *openAPISchemaBuilder) error {
	comps := ensureMappingKey(root, "components")
	schemasNode := ensureMappingKey(comps, "schemas")

	existing := map[string]*yaml.Node{}
	existingOrder := make([]string, 0, len(schemasNode.Content)/2)
	for i := 0; i+1 < len(schemasNode.Content); i += 2 {
		name := schemasNode.Content[i].Value
		existing[name] = schemasNode.Content[i+1]
		existingOrder = append(existingOrder, name)
	}

	needed := reachableSchemaRefs(pathsNode, overwrittenOps, existing)
	var content []*yaml.Node
	for _, name := range existingOrder {
		if !needed[name] {
			continue
		}
		if _, generated := builder.schemas[name]; generated {
			return fmt.Errorf("generated schema name %q collides with kept request/error schema", name)
		}
		val := existing[name]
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

func sortedIntKeys(m map[int]*yaml.Node) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
