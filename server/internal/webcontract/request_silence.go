package webcontract

import (
	"fmt"
	"go/types"
	"strings"
)

// silenceBody leaves out of a body the forms the scope names, a route that
// reads them without sending them: the handler still reads them, the document
// does not describe them. What is left out is returned as gaps, named as
// undocumentedGaps names them, so that the gap list keeps the same lines.
// Words: "multipart", "text", "raw" (a form read), "json" (every type decoded)
// and "keep=<Name>" (only the decoded type named Name, the others are left out).
func silenceBody(body bodyRead, words string) (bodyRead, []string, error) {
	var gaps []string
	if words == "" {
		return body, nil, nil
	}
	for _, word := range strings.Split(words, ",") {
		switch {
		case word == "multipart" && body.form:
			body.form = false
			gaps = append(gaps, "(multipart)")
		case word == "text" && body.text:
			body.text = false
			gaps = append(gaps, "(text)")
		case word == "raw" && body.raw:
			body.raw = false
			gaps = append(gaps, "(raw)")
		case word == "json" && len(body.types) > 0:
			for _, t := range body.types {
				gaps = append(gaps, decodedGaps(t)...)
			}
			body.types = nil
		case strings.HasPrefix(word, "keep="):
			kept, left := keepNamedType(body.types, strings.TrimPrefix(word, "keep="))
			if len(kept) == 0 {
				return body, nil, fmt.Errorf("silent %q: no decoded type has that name", word)
			}
			for _, t := range left {
				gaps = append(gaps, decodedGaps(t)...)
			}
			body.types = kept
		case word == "multipart" || word == "text" || word == "raw" || word == "json":
			return body, nil, fmt.Errorf("silent %q: the handler does not read it", word)
		default:
			return body, nil, fmt.Errorf("silent %q: unknown word", word)
		}
	}
	return body, gaps, nil
}

// keepNamedType keeps the decoded types named name and returns the others.
func keepNamedType(decoded []types.Type, name string) (kept, left []types.Type) {
	for _, t := range decoded {
		named, ok := types.Unalias(t).(*types.Named)
		if ok && named.Obj().Name() == name {
			kept = append(kept, t)
		} else {
			left = append(left, t)
		}
	}
	return kept, left
}

// decodedGaps names what a decoded type that the document leaves out holds:
// each field of a struct, as undocumentedGaps does, "*" for any other type.
func decodedGaps(t types.Type) []string {
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return []string{"*"}
	}
	var out []string
	for _, f := range visibleFields(st) {
		out = append(out, f.name)
	}
	return out
}
