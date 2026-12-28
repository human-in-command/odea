package domain

import (
	"cmp"
	"slices"
	"strings"
)

type DeclaredNames map[string][]string

func (n DeclaredNames) Add(id string) {
	low := strings.ToLower(strings.TrimSpace(id))
	for _, name := range []string{low, BareModelID(id), CanonicalModelID(id)} {
		if name != "" && !slices.Contains(n[name], id) {
			n[name] = append(n[name], id)
		}
	}
}

// Match ignores declaration order: a matching provider wins, then the closest name (#2889).
func (n DeclaredNames) Match(modelID, provider string, allowed func(string) bool) (string, bool) {
	low := strings.ToLower(strings.TrimSpace(modelID))
	if len(n) == 0 || low == "" {
		return "", false
	}
	names := []string{low}
	bare := BareModelID(modelID)
	if bare != "" && bare != low {
		names = append(names, bare)
	}
	for _, suffix := range []string{"-medium", "-high", "-low"} {
		names = append(names, low+suffix)
		if bare != "" && bare != low {
			names = append(names, bare+suffix)
		}
	}
	prefix := strings.ToLower(strings.TrimSpace(provider)) + "/"
	rank := func(id, name string) []int {
		idLow := strings.ToLower(strings.TrimSpace(id))
		rank := []int{1, 2}
		if strings.HasPrefix(idLow, prefix) {
			rank[0] = 0
		}
		switch name {
		case idLow:
			rank[1] = 0
		case BareModelID(id):
			rank[1] = 1
		}
		return rank
	}
	for _, name := range names {
		var candidates []string
		for _, id := range n[name] {
			if allowed == nil || allowed(id) {
				candidates = append(candidates, id)
			}
		}
		if len(candidates) > 0 {
			return slices.MinFunc(candidates, func(a, b string) int {
				return cmp.Or(slices.Compare(rank(a, name), rank(b, name)), cmp.Compare(a, b))
			}), true
		}
	}
	return "", false
}
