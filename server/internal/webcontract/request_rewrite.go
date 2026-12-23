package webcontract

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
	"sort"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// requestScope says which request bodies of the document are written from the
// Go types. The other ones are left as they are.
type requestScope struct {
	// areas holds the handler packages whose bodies are generated.
	areas map[string]bool
	// undocumented lists the routes, "METHOD /path", that decode a body the
	// document does not describe. The list only gets shorter.
	undocumented map[string]bool
	// unread names, for a route whose documented body no handler reads, the Go
	// type that describes it.
	unread map[string]string
	// mapped routes decode into a map: the type named says what it holds.
	mapped map[string]string
	// restated routes decode into a map and re-encode it into the type named,
	// which refuses what it does not hold: a test of the handler package checks it.
	restated map[string]string
}

// applyRequests writes the requestBody of every route in scope from the type
// its handler decodes into, keeping the order of what the document holds.
func applyRequests(pathsNode *yaml.Node, routes []Route, b *requestBuilder, scope requestScope) error {
	ops, _, _, _ := indexExistingPaths(pathsNode)
	listed := map[string]bool{}
	inScope := false // another package than the one the lists are about
	for _, r := range routes {
		if !scope.areas[r.area] {
			continue
		}
		inScope = true
		method, path, _ := strings.Cut(r.Pattern, " ")
		op := ops[opKey(method, path)]
		if op == nil || method == "GET" {
			continue
		}
		label := r.Pattern + " (" + r.handler + ")"
		if len(r.body.errs) > 0 {
			b.errs = append(b.errs, label+": "+strings.Join(r.body.errs, "; "))
			continue
		}
		unread, isUnread := scope.unread[r.Pattern]
		mapped, isMapped := scope.mapped[r.Pattern]
		restated, isRestated := scope.restated[r.Pattern]
		listed[r.Pattern] = isUnread || isMapped || isRestated || scope.undocumented[r.Pattern]
		switch {
		case isMapped:
			b.mappedBody(label, path, mapped, r, op)
		case isRestated:
			b.restatedBody(label, path, restated, r, op)
		case isUnread:
			b.unreadBody(label, path, unread, r, op)
		case scope.undocumented[r.Pattern]:
			b.checkUndocumented(label, r.Pattern, op, r.body)
		default:
			b.applyRoute(label, path, op, r.body)
		}
	}
	if inScope {
		b.staleEntries(scope, listed)
	}
	if len(b.errs) == 0 {
		return nil
	}
	sort.Strings(b.errs)
	return fmt.Errorf("request bodies the generator cannot write:\n  %s", strings.Join(b.errs, "\n  "))
}

// staleEntries refuses a listed pattern that no route in scope has.
func (b *requestBuilder) staleEntries(scope requestScope, listed map[string]bool) {
	patterns := slices.Concat(slices.Collect(maps.Keys(scope.undocumented)), slices.Collect(maps.Keys(scope.unread)), slices.Collect(maps.Keys(scope.mapped)), slices.Collect(maps.Keys(scope.restated)))
	for _, pattern := range patterns {
		if !listed[pattern] {
			b.errs = append(b.errs, pattern+": listed, but no route in scope has this pattern")
		}
	}
}

// checkUndocumented refuses a listed route that is documented or reads nothing,
// and names what it holds in the gaps.
func (b *requestBuilder) checkUndocumented(label, pattern string, op *yaml.Node, body bodyRead) {
	_, documented := jsonRequestSchema(op)
	if documented || len(body.types) == 0 && !body.form && !body.text && !body.raw {
		b.errs = append(b.errs, label+": remove it from the list of undocumented bodies")
	}
	b.undocumentedGaps(pattern, body)
}

// applyRoute writes the request body of one operation, or says why it cannot.
func (b *requestBuilder) applyRoute(label, path string, op *yaml.Node, body bodyRead) {
	existing, documented := jsonRequestSchema(op)
	undescribed := body.form && !hasMedia(op, "multipart/form-data") ||
		body.text && !hasMedia(op, "text/plain") ||
		body.raw && !hasMedia(op, "application/octet-stream")
	switch {
	case undescribed:
		b.errs = append(b.errs, label+": the handler reads a form, a text or a raw body the document does not describe")
	case len(body.types) == 0 && !documented:
	case len(body.types) == 0:
		b.errs = append(b.errs, label+": the document describes a body the handler does not decode")
	case !documented:
		b.errs = append(b.errs, label+": the handler decodes a body the document does not describe")
	case len(body.types) > 1:
		b.errs = append(b.errs, label+": the handler decodes the body into several types")
	default:
		required, schema := b.body(label, path, body.types[0])
		writeRequestBody(op, required, orderLike(schema, existing))
	}
}

// unreadBody writes a documented body that the handler does not read.
func (b *requestBuilder) unreadBody(label, path, name string, r Route, op *yaml.Node) {
	existing, documented := jsonRequestSchema(op)
	obj := b.lookupType(name)
	if !documented || len(r.body.types) > 0 || obj == nil {
		b.errs = append(b.errs, label+": remove it from the list of unread bodies")
		return
	}
	required, schema := b.body(label, path, obj.Type())
	writeRequestBody(op, required, orderLike(schema, existing))
	b.gap("(body)", "unread")
}

// mappedBody writes the declared shape of a body the handler decodes into a map,
// once the keys it reads are the fields of that shape.
func (b *requestBuilder) mappedBody(label, path, name string, r Route, op *yaml.Node) {
	obj := b.lookupType(name)
	if obj == nil {
		b.errs = append(b.errs, label+": remove it from the list of mapped bodies")
		return
	}
	st, isStruct := obj.Type().Underlying().(*types.Struct)
	keys, opaque, err := mapKeysRead(b.pkg, r.handler)
	if err != nil || len(opaque) > 0 || !isStruct {
		b.errs = append(b.errs, fmt.Sprintf("%s: the keys read from the body cannot be listed %v %v", label, opaque, err))
		return
	}
	var declared []string
	for _, f := range visibleFields(st) {
		declared = append(declared, f.name)
	}
	slices.Sort(declared)
	if !slices.Equal(keys, declared) {
		b.errs = append(b.errs, fmt.Sprintf("%s: the handler reads %v, %s declares %v", label, keys, name, declared))
		return
	}
	b.restatedBody(label, path, name, r, op)
}

// restatedBody writes the declared type of a body the handler decodes into a map.
func (b *requestBuilder) restatedBody(label, path, name string, r Route, op *yaml.Node) {
	existing, documented := jsonRequestSchema(op)
	obj := b.lookupType(name)
	if !documented || len(r.body.types) != 1 || obj == nil || !isMap(r.body.types[0]) {
		b.errs = append(b.errs, label+": remove it from the list of mapped bodies")
		return
	}
	required, schema := b.body(label, path, obj.Type())
	writeRequestBody(op, required, orderLike(schema, existing))
}

func isMap(t types.Type) bool {
	_, ok := t.Underlying().(*types.Map)
	return ok
}

// undocumentedGaps names everything a body the document omits holds, so that a
// field added to it shows in the list of gaps.
func (b *requestBuilder) undocumentedGaps(route string, body bodyRead) {
	b.pattern = route
	for media, read := range map[string]bool{"(multipart)": body.form, "(text)": body.text, "(raw)": body.raw} {
		if read {
			b.gap(media, "hidden")
		}
	}
	for _, t := range body.types {
		st, ok := t.Underlying().(*types.Struct)
		if !ok {
			b.gap("*", "hidden")
			continue
		}
		for _, f := range visibleFields(st) {
			b.gap(f.name, "hidden")
		}
	}
}

func jsonRequestSchema(op *yaml.Node) (*yaml.Node, bool) {
	node := op
	for _, key := range []string{"requestBody", "content", "application/json", "schema"} {
		next, ok := mapLookup(node, key)
		if !ok {
			return nil, false
		}
		node = next
	}
	return node, true
}

func hasMedia(op *yaml.Node, media string) bool {
	node := op
	for _, key := range []string{"requestBody", "content", media} {
		next, ok := mapLookup(node, key)
		if !ok {
			return false
		}
		node = next
	}
	return true
}

// writeRequestBody replaces the required flag and the JSON schema, and keeps the
// other media types of the body.
func writeRequestBody(op *yaml.Node, required bool, schema *yaml.Node) {
	body, _ := mapLookup(op, "requestBody")
	setPair(body, "required", boolNode(required))
	content, _ := mapLookup(body, "content")
	media, _ := mapLookup(content, "application/json")
	setPair(media, "schema", schema)
}

func setPair(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = orderLike(value, m.Content[i+1])
			return
		}
	}
	appendPair(m, key, value)
}

// orderLike returns fresh with the key order, list order and style of old, so
// that a body the types describe exactly leaves the document byte for byte.
func orderLike(fresh, old *yaml.Node) *yaml.Node {
	if old == nil || fresh == nil || old.Kind != fresh.Kind {
		return fresh
	}
	if fresh.Kind == yaml.ScalarNode {
		if fresh.Value == old.Value && fresh.ShortTag() == old.ShortTag() {
			return old
		}
		return fresh
	}
	out := *old
	out.Content = nil
	if len(old.Content) == 0 {
		out.Style = fresh.Style
	}
	if fresh.Kind == yaml.MappingNode {
		orderMapping(&out, fresh, old)
	} else {
		orderSequence(&out, fresh, old)
	}
	return &out
}

func orderMapping(out, fresh, old *yaml.Node) {
	done := map[string]bool{}
	for i := 0; i+1 < len(old.Content); i += 2 {
		key := old.Content[i].Value
		if value, ok := mapLookup(fresh, key); ok {
			out.Content = append(out.Content, old.Content[i], orderLike(value, old.Content[i+1]))
			done[key] = true
		}
	}
	for i := 0; i+1 < len(fresh.Content); i += 2 {
		if !done[fresh.Content[i].Value] {
			out.Content = append(out.Content, fresh.Content[i], fresh.Content[i+1])
		}
	}
}

// orderSequence matches scalars (required names, enum values) by value and
// other items (union branches) by position.
func orderSequence(out, fresh, old *yaml.Node) {
	used := make([]bool, len(fresh.Content))
	for i, o := range old.Content {
		if o.Kind != yaml.ScalarNode {
			if i < len(fresh.Content) && !used[i] {
				out.Content, used[i] = append(out.Content, orderLike(fresh.Content[i], o)), true
			}
			continue
		}
		for j, f := range fresh.Content {
			if !used[j] && f.Kind == yaml.ScalarNode && f.Value == o.Value && f.ShortTag() == o.ShortTag() {
				out.Content, used[j] = append(out.Content, o), true
				break
			}
		}
	}
	for j, f := range fresh.Content {
		if !used[j] {
			out.Content = append(out.Content, f)
		}
	}
}
