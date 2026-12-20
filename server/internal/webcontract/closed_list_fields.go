package webcontract

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

// closedListFieldNames lists JSON field names that normally carry a closed-list
// domain enum rather than free-form text.
var closedListFieldNames = map[string]bool{
	"state":                  true,
	"kind":                   true,
	"status":                 true,
	"level":                  true,
	"access_mode":            true,
	"effective_access_mode":  true,
	"billing_tier":           true,
	"detected_billing_tier":  true,
	"effective_billing_tier": true,
	"billing_tier_override":  true,
	"trigger_kind":           true,
	"thread_state":           true,
	"wake_mode":              true,
	"mode":                   true,
	"actor_kind":             true,
	"requester_kind":         true,
	"author_kind":            true,
}

// ClosedListStringField is a Go response struct field whose JSON name belongs to
// closedListFieldNames, whose leaf type is plain string, and that has no
// `// exception: <reason>` comment.
type ClosedListStringField struct {
	File  string
	Line  int
	Route string
	Path  string
	Field string
}

// String formats a ClosedListStringField for test output.
func (f ClosedListStringField) String() string {
	return fmt.Sprintf("%s:%d %s (%s %s)", f.File, f.Line, f.Field, f.Route, f.Path)
}

// ClosedListStringFields walks every JSON response type of every route of pkg
// under prefix (including routes with several response types) and reports each
// field whose JSON name is in closedListFieldNames, whose leaf type is plain
// string, and that lacks a written `// exception: <reason>` comment.
func ClosedListStringFields(pkg *Package, prefix string) ([]ClosedListStringField, error) {
	routes, err := Routes(pkg, prefix)
	if err != nil {
		return nil, err
	}
	fieldDocs := indexFieldComments(pkg)
	seenLoc := map[string]bool{}
	var out []ClosedListStringField
	for _, route := range routes {
		for _, ty := range route.Types {
			w := &closedListWalker{
				pkg:       pkg,
				fieldDocs: fieldDocs,
				route:     route.Pattern,
				seen:      map[string]bool{},
				seenLoc:   seenLoc,
				out:       &out,
			}
			w.value(ty, "$", 0)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Route != out[j].Route {
			return out[i].Route < out[j].Route
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

type closedListWalker struct {
	pkg       *Package
	fieldDocs map[token.Pos]string
	route     string
	seen      map[string]bool
	seenLoc   map[string]bool
	out       *[]ClosedListStringField
}

func (w *closedListWalker) value(t types.Type, at string, depth int) {
	if depth > 12 {
		return
	}
	code := shapeOf(t)
	switch code.kind {
	case "array":
		w.value(code.elem, at+"[]", depth+1)
	case "map":
		w.value(code.elem, at+"{}", depth+1)
	case "object":
		if code.key != "" {
			if w.seen[code.key] {
				return
			}
			w.seen[code.key] = true
			defer delete(w.seen, code.key)
		}
		w.object(code.st, at, depth)
	}
}

func (w *closedListWalker) object(st *types.Struct, at string, depth int) {
	for _, f := range visibleFields(st) {
		path := at + "." + f.name
		if closedListFieldNames[f.name] && isPlainStringLeaf(f.typ) && !hasExceptionReason(w.fieldDocs[f.pos]) {
			pos := w.pkg.Fset.Position(f.pos)
			file := filepath.Base(pos.Filename)
			locKey := fmt.Sprintf("%s:%d", file, pos.Line)
			if !w.seenLoc[locKey] {
				w.seenLoc[locKey] = true
				*w.out = append(*w.out, ClosedListStringField{
					File:  file,
					Line:  pos.Line,
					Route: w.route,
					Path:  path,
					Field: f.name,
				})
			}
		}
		w.value(f.typ, path, depth+1)
	}
}

func indexFieldComments(pkg *Package) map[token.Pos]string {
	out := map[token.Pos]string{}
	for _, file := range pkg.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok || st.Fields == nil {
				return true
			}
			for _, field := range st.Fields.List {
				text := strings.TrimSpace(field.Doc.Text() + "\n" + field.Comment.Text())
				if text == "" {
					continue
				}
				if len(field.Names) == 0 {
					out[field.Type.Pos()] = text
					continue
				}
				for _, name := range field.Names {
					out[name.Pos()] = text
				}
			}
			return true
		})
	}
	return out
}

func hasExceptionReason(comment string) bool {
	for _, line := range strings.Split(comment, "\n") {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(strings.ToLower(trimmed), "exception:"); ok {
			if strings.TrimSpace(rest) != "" {
				return true
			}
		}
	}
	return false
}
