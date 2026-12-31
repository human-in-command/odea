package webcontract

import (
	"fmt"
	"go/types"
	"strings"
)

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

func decodedGaps(decoded types.Type) []string {
	shape, ok := decoded.Underlying().(*types.Struct)
	if !ok {
		return []string{"*"}
	}
	var out []string
	for _, f := range visibleFields(shape) {
		out = append(out, f.name)
	}
	return out
}
