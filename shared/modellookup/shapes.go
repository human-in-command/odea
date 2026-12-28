package modellookup

import (
	"strings"

	"odea/shared/apiv3"
)

const (
	maxModelWindow = 100_000_000
	maxLookupQueue = 64
)

func BareID(model string) string {
	norm := strings.ToLower(strings.TrimSpace(model))
	if slash := strings.LastIndexByte(norm, '/'); slash >= 0 {
		norm = norm[slash+1:]
	}
	return norm
}

func CanonicalID(model string, canonicalPrefixes []string) string {
	norm := BareID(model)
	if colon := strings.IndexByte(norm, ':'); colon >= 0 {
		norm = norm[:colon]
	}
	for _, prefix := range canonicalPrefixes {
		if pos := strings.Index(norm, prefix); pos > 0 {
			norm = norm[pos:]
			break
		}
	}
	return norm
}

func StripColonSuffix(name string) string {
	slash := strings.LastIndexByte(name, '/')
	colon := strings.LastIndexByte(name, ':')
	if colon <= 0 || colon < slash {
		return name
	}
	return strings.TrimSpace(name[:colon])
}

func StripVersionSuffix(name string) string {
	pos := len(name)
	for pos > 0 && name[pos-1] >= '0' && name[pos-1] <= '9' {
		pos--
	}
	if pos == len(name) || pos < 3 {
		return name
	}
	if name[pos-2] == '-' && name[pos-1] == 'v' {
		return name[:pos-2]
	}
	return name
}

func StripDateSuffix(name string) string {
	if len(name) <= 9 || name[len(name)-9] != '-' {
		return name
	}
	digits := name[len(name)-8:]
	for i := 0; i < 8; i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return name
		}
	}
	return name[:len(name)-9]
}

func StripEffortSuffix(name string) string {
	for _, eff := range apiv3.AllEffortLevels() {
		suf := "-" + string(eff)
		if len(name) > len(suf) && strings.HasSuffix(name, suf) {
			return strings.TrimSuffix(name, suf)
		}
	}
	return name
}

func stripCanonicalPrefix(name string, canonicalPrefixes []string) string {
	for _, prefix := range canonicalPrefixes {
		if pos := strings.Index(name, prefix); pos > 0 {
			return name[pos:]
		}
	}
	return name
}

func stripDotVendorPrefix(name string) string {
	slash := strings.LastIndexByte(name, '/')
	cut := -1
	for i := slash + 1; i+1 < len(name); i++ {
		if name[i] == '.' && name[i+1] >= 'a' && name[i+1] <= 'z' {
			cut = i + 1
		}
	}
	if cut > 0 && cut < len(name) {
		return name[cut:]
	}
	return name
}

func buildLookupShapes(base string, canonicalPrefixes []string) []string {
	if base == "" {
		return nil
	}
	out := make([]string, 0, 12)
	seen := make(map[string]bool, 12)
	add := func(cand string) {
		cand = strings.TrimSpace(cand)
		if cand == "" || seen[cand] || len(out) >= maxLookupQueue {
			return
		}
		seen[cand] = true
		out = append(out, cand)
	}

	roots := []string{base}
	if slash := strings.LastIndexByte(base, '/'); slash >= 0 && slash+1 < len(base) {
		roots = append(roots, strings.TrimSpace(base[slash+1:]))
	}
	for _, root := range roots {
		add(root)
	}
	for _, root := range roots {
		if stripped := stripCanonicalPrefix(root, canonicalPrefixes); stripped != root {
			add(stripped)
		}
		if stripped := stripDotVendorPrefix(root); stripped != root {
			add(stripped)
		}
	}

	for cursor := 0; cursor < len(out) && len(out) < maxLookupQueue; cursor++ {
		current := out[cursor]
		if next := StripColonSuffix(current); next != current {
			add(next)
		}
		if next := StripVersionSuffix(current); next != current {
			add(next)
		}
		if next := StripDateSuffix(current); next != current {
			add(next)
		}
		if next := StripEffortSuffix(current); next != current {
			add(next)
		}
	}
	return out
}

func validWindowTokens(tokens int) int {
	if tokens < 1 || tokens > maxModelWindow {
		return 0
	}
	return tokens
}
