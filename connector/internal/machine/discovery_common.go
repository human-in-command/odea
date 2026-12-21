package machine

// Naming repositories, shared between Unix (discovery.go) and Windows
// (discovery_windows_pure.go).

import (
	"fmt"
	"regexp"
	"strings"
)

var reUnclean = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func cleanName(name string) string {
	n := strings.Trim(reUnclean.ReplaceAllString(name, "-"), "-.")
	if len(n) > 90 {
		n = n[:90] // ASCII only after the replacement
	}
	if n != "" && isASCIIAlnum(n[0]) {
		return n
	}
	if n != "" {
		return "d-" + n
	}
	return "depot"
}

func isASCIIAlnum(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// Name follows `nommer`: paths → unique names; the folder name, then
// `parent-name`, then `-2`, `-3`… The names in `pris` are never reassigned.
func Name(paths []string, taken map[string]bool) []Pair {
	return nameWith(paths, taken, Base, Dir)
}

// nameWith: Name, with paths cut by `baseOf` and `dirOf` (those of
// Windows, tested everywhere).
func nameWith(paths []string, taken map[string]bool, baseOf, dirOf func(string) string) []Pair {
	var out []Pair
	dans := map[string]bool{}
	for _, c := range paths {
		b := baseOf(c)
		if b == "" {
			b = "root"
		}
		base := cleanName(b)
		name := base
		if taken[name] || dans[name] {
			name = cleanName(baseOf(dirOf(c)) + "-" + base)
		}
		for i := 2; taken[name] || dans[name]; i++ {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		dans[name] = true
		out = append(out, Pair{name, c})
	}
	return out
}
