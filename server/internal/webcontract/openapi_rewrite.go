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
// summaries, descriptions, parameters, non-2xx responses, untypable routes, and
// custom x-* extensions intact. The request bodies of the areas switched to
// generation are rewritten from the types their handlers decode.
func RewriteOpenAPI(pkg *Package, prefix string, raw []byte) ([]byte, error) {
	// The repository scope lists routes of the repository: another tree, such as
	// a test fixture, has none of them.
	var scope requestScope
	if pkg.Types != nil && pkg.Types.Path() == repositoryHandlers {
		scope = repositoryRequests
	}
	return rewriteOpenAPI(pkg, prefix, raw, scope)
}

func rewriteOpenAPI(pkg *Package, prefix string, raw []byte, scope requestScope) ([]byte, error) {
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
	overwrittenOps, err := applyRoutes(pathsNode, routes, routeNodes)
	if err != nil {
		return nil, err
	}
	requests := newRequestBuilder(pkg)
	if err := applyRequests(pathsNode, routes, requests, scope); err != nil {
		return nil, err
	}
	if err := updateComponentSchemas(root, pathsNode, overwrittenOps, builder, requests.schemas); err != nil {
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
	pattern    string
	key        string
	method     string
	path       string
	pathParams []RoutePathParam
	responses  map[int]*yaml.Node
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
			pattern:    r.Pattern,
			key:        opKey(method, path),
			method:     strings.ToLower(method),
			path:       path,
			pathParams: r.PathParams,
			responses:  resps,
		})
	}
	return out
}

// applyRoutes updates existing operations in place and inserts missing Go routes
// next to their longest-prefix neighbors without re-sorting existing paths.
// It returns the set of normalized operation keys whose 2xx responses were
// written from Go types.
func applyRoutes(pathsNode *yaml.Node, routes []Route, built []builtRoute) (map[string]bool, error) {
	existingOps, pathNodes, opIDs, neighborSecs := indexExistingPaths(pathsNode)
	overwritten := map[string]bool{}
	for i, br := range built {
		if op, ok := existingOps[br.key]; ok {
			if len(routes[i].Responses) > 0 {
				updateOperation2xx(op, br.responses)
				overwritten[br.key] = true
			}
			continue
		}
		if err := insertMissingRoute(pathsNode, br, pathNodes, neighborSecs, opIDs); err != nil {
			return nil, err
		}
		if len(routes[i].Responses) > 0 {
			overwritten[br.key] = true
		}
	}
	return overwritten, nil
}

func indexExistingPaths(pathsNode *yaml.Node) (map[string]*yaml.Node, map[string]*yaml.Node, map[string]string, []routeSecurity) {
	existingOps := map[string]*yaml.Node{}
	pathNodes := map[string]*yaml.Node{}
	opIDs := map[string]string{}
	var neighborSecs []routeSecurity
	for i := 0; i+1 < len(pathsNode.Content); i += 2 {
		p := pathsNode.Content[i].Value
		item := pathsNode.Content[i+1]
		if item.Kind != yaml.MappingNode {
			continue
		}
		pathNodes[opKey("", p)] = item
		for _, m := range specMethods {
			op, ok := mapLookup(item, m)
			if !ok || op.Kind != yaml.MappingNode {
				continue
			}
			existingOps[opKey(strings.ToUpper(m), p)] = op
			if idNode, ok := mapLookup(op, "operationId"); ok && idNode.Kind == yaml.ScalarNode && idNode.Value != "" {
				opIDs[idNode.Value] = strings.ToUpper(m) + " " + p
			}
			if secNode, ok := mapLookup(op, "security"); ok {
				neighborSecs = append(neighborSecs, routeSecurity{path: p, tag: firstTag(op), security: secNode})
			}
		}
	}
	return existingOps, pathNodes, opIDs, neighborSecs
}

func insertMissingRoute(pathsNode *yaml.Node, br builtRoute, pathNodes map[string]*yaml.Node, neighborSecs []routeSecurity, opIDs map[string]string) error {
	normPath := opKey("", br.path)
	newOp, err := buildNewOperation(br, pathNodes[normPath], neighborSecs, opIDs)
	if err != nil {
		return err
	}
	if pathItem, ok := pathNodes[normPath]; ok {
		insertOperationInMethodOrder(pathItem, br.method, newOp)
		return nil
	}
	pathItem := mappingNode(br.method, newOp)
	insertPathNearNeighbors(pathsNode, br.path, pathItem)
	pathNodes[normPath] = pathItem
	return nil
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

type routeSecurity struct {
	path     string
	tag      string
	security *yaml.Node
}

func firstTag(op *yaml.Node) string {
	tags, ok := mapLookup(op, "tags")
	if !ok || tags.Kind != yaml.SequenceNode || len(tags.Content) == 0 {
		return ""
	}
	return tags.Content[0].Value
}

func buildNewOperation(br builtRoute, samePathItem *yaml.Node, neighborSecs []routeSecurity, opIDs map[string]string) (*yaml.Node, error) {
	opID := makeOperationID(br.method, br.path)
	if owner, taken := opIDs[opID]; taken {
		return nil, fmt.Errorf("generated operationId %q for %s collides with %s", opID, br.pattern, owner)
	}
	opIDs[opID] = br.pattern

	tag := inferRouteTag(br.path)
	secNode, err := resolveNeighborSecurity(br.pattern, br.path, tag, samePathItem, neighborSecs)
	if err != nil {
		return nil, err
	}

	paramNodes, err := buildPathParamNodes(br.pattern, br.pathParams)
	if err != nil {
		return nil, err
	}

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

	pairs := []any{
		"operationId", strNode(opID),
		"summary", strNode(""),
		"tags", sequenceNode(strNode(tag)),
		"security", cloneNode(secNode),
	}
	if len(paramNodes) > 0 {
		pairs = append(pairs, "parameters", sequenceNode(paramNodes...))
	}
	if !refusesNeverInJSON(br.path) {
		respsPairs = append(respsPairs, singleQuotedStrNode("4XX"), refusalResponseNode())
	}
	pairs = append(pairs, "responses", &yaml.Node{Kind: yaml.MappingNode, Content: respsPairs})
	return mappingNode(pairs...), nil
}

// refusalResponseNode is the 4XX block every route carries: a domain or
// validation refusal in the ErrorResponse shape.
func refusalResponseNode() *yaml.Node {
	return responseObjectNode("Domain or validation refusal",
		mappingNode("$ref", strNode("#/components/schemas/ErrorResponse")))
}

// refusesNeverInJSON lists the routes whose handler serves a static asset and
// never answers a refusal in JSON.
func refusesNeverInJSON(path string) bool {
	return path == "/api/v3/ui/sw.js"
}

func buildPathParamNodes(route string, params []RoutePathParam) ([]*yaml.Node, error) {
	if len(params) == 0 {
		return nil, nil
	}
	out := make([]*yaml.Node, 0, len(params))
	for _, p := range params {
		if p.Type == "" {
			return nil, fmt.Errorf("cannot determine type of path parameter %q for %s", p.Name, route)
		}
		out = append(out, mappingNode(
			"name", strNode(p.Name),
			"in", strNode("path"),
			"required", boolNode(true),
			"schema", mappingNode("type", strNode(p.Type)),
		))
	}
	return out, nil
}

func resolveNeighborSecurity(route, path, tag string, samePathItem *yaml.Node, neighbors []routeSecurity) (*yaml.Node, error) {
	nodes := samePathSecurityNodes(samePathItem)
	if len(nodes) == 0 {
		nodes = prefixNeighborSecurityNodes(path, neighbors)
	}
	if len(nodes) == 0 {
		nodes = tagNeighborSecurityNodes(tag, neighbors)
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("cannot determine default security for %s from neighboring routes", route)
	}
	sec, ok := unanimousSecurity(nodes)
	if !ok {
		return nil, fmt.Errorf("cannot determine default security for %s: neighboring routes disagree on security", route)
	}
	return sec, nil
}

func samePathSecurityNodes(samePathItem *yaml.Node) []*yaml.Node {
	if samePathItem == nil {
		return nil
	}
	var same []*yaml.Node
	for _, m := range specMethods {
		if op, ok := mapLookup(samePathItem, m); ok {
			if sec, ok := mapLookup(op, "security"); ok {
				same = append(same, sec)
			}
		}
	}
	return same
}

func prefixNeighborSecurityNodes(path string, neighbors []routeSecurity) []*yaml.Node {
	bestDepth := 0
	for _, nb := range neighbors {
		if d := commonPrefixDepth(nb.path, path); d > bestDepth {
			bestDepth = d
		}
	}
	if bestDepth < 3 {
		return nil
	}
	var bestSecs []*yaml.Node
	for _, nb := range neighbors {
		if commonPrefixDepth(nb.path, path) == bestDepth {
			bestSecs = append(bestSecs, nb.security)
		}
	}
	return bestSecs
}

func tagNeighborSecurityNodes(tag string, neighbors []routeSecurity) []*yaml.Node {
	var tagSecs []*yaml.Node
	for _, nb := range neighbors {
		if nb.tag == tag {
			tagSecs = append(tagSecs, nb.security)
		}
	}
	return tagSecs
}

func unanimousSecurity(nodes []*yaml.Node) (*yaml.Node, bool) {
	if len(nodes) == 0 {
		return nil, false
	}
	want := marshalNodeKey(nodes[0])
	for _, n := range nodes[1:] {
		if marshalNodeKey(n) != want {
			return nil, false
		}
	}
	return nodes[0], true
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

func sortedIntKeys(m map[int]*yaml.Node) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	return keys
}
