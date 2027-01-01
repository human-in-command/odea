package domain

import "strings"

// Every comparison of such paths goes through it, so that two spellings of one Windows folder never count as two.
// It does not validate the path: use CanonicalRepoPathKey to reject relative, root, or non-canonical paths.
func RepoPathKey(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if IsWindowsStylePath(s) {
		s = strings.ToLower(strings.ReplaceAll(s, "/", `\`))
		for len(s) > 3 && strings.HasSuffix(s, `\`) {
			s = s[:len(s)-1]
		}
		return s
	}
	for len(s) > 1 && strings.HasSuffix(s, "/") {
		s = s[:len(s)-1]
	}
	return s
}

func IsWindowsStylePath(p string) bool {
	if len(p) >= 2 && p[1] == ':' && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= 'A' && p[0] <= 'Z')) {
		return true
	}
	return strings.Contains(p, `\`)
}

func SameRepoPath(a, b string) bool {
	ka := RepoPathKey(a)
	return ka != "" && ka == RepoPathKey(b)
}

func isPathChoiceKind(kind string) bool {
	switch normalizeZDRChoiceKind(kind) {
	case ChoiceKindRepository, ChoiceKindRoot, ChoiceKindTrustedRoot:
		return true
	}
	return false
}

// Rows written under another spelling of the same folder never contradict each other, so only the latest decided one counts.
func CollapseChoiceSpellings(choices []InventoryChoice) []InventoryChoice {
	type slot struct {
		kind ChoiceKind
		key  string
	}
	winner := make(map[slot]int, len(choices))
	for i, c := range choices {
		if !isPathChoiceKind(c.Kind) {
			continue
		}
		s := slot{normalizeZDRChoiceKind(c.Kind), RepoPathKey(c.Key)}
		if j, ok := winner[s]; !ok || !c.DecidedAt.Before(choices[j].DecidedAt) {
			winner[s] = i
		}
	}
	out := make([]InventoryChoice, 0, len(choices))
	for i, c := range choices {
		if isPathChoiceKind(c.Kind) && winner[slot{normalizeZDRChoiceKind(c.Kind), RepoPathKey(c.Key)}] != i {
			continue
		}
		out = append(out, c)
	}
	return out
}

// An installed connector looks a root up by its own spelling, while a newer decision may sit under the canonical one.
func AlignChoiceSpellings(choices []InventoryChoice) []InventoryChoice {
	type slot struct {
		kind ChoiceKind
		key  string
	}
	latest := make(map[slot]string)
	for _, c := range CollapseChoiceSpellings(choices) {
		if isPathChoiceKind(c.Kind) {
			latest[slot{normalizeZDRChoiceKind(c.Kind), RepoPathKey(c.Key)}] = c.State
		}
	}
	out := make([]InventoryChoice, len(choices))
	copy(out, choices)
	for i := range out {
		if isPathChoiceKind(out[i].Kind) {
			out[i].State = latest[slot{normalizeZDRChoiceKind(out[i].Kind), RepoPathKey(out[i].Key)}]
		}
	}
	return out
}
