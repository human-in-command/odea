package zcode

import (
	"regexp"
	"strings"
)

var unsafeRe = regexp.MustCompile(`[^\w@%+=:,./-]`)

// Quoting follows Python's shlex.quote: the shell commands must match it.
func quote(s string) string {
	if s == "" {
		return "''"
	}
	if !unsafeRe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

func joinPath(words []string) string {
	q := make([]string, len(words))
	for i, m := range words {
		q[i] = quote(m)
	}
	return strings.Join(q, " ")
}
