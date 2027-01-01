package machine

import (
	"fmt"
	"regexp"
	"strings"
)

var reUnclean = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func cleanName(name string) string {
	n := strings.Trim(reUnclean.ReplaceAllString(name, "-"), "-.")
	if len(n) > 90 {
		n = n[:90]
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

func Name(paths []string, taken map[string]bool) []Pair {
	return nameWith(paths, taken, Base, Dir)
}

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
