package postgres

import (
	"strconv"
	"strings"

	"odea/server/internal/domain"
)

// Typed text never becomes an operator: words are letters, digits and marks, quoted; literals go through phraseto_tsquery, which reads them as data.
// Without a term the expression is empty, and the caller must then match everything.
func memoryTSQuerySQL(terms []domain.MemorySearchTerm, firstArg int) (expr string, args []any) {
	parts := make([]string, 0, len(terms))
	placeholder := func(value string) string {
		args = append(args, value)
		return "$" + strconv.Itoa(firstArg+len(args)-1) + "::text"
	}
	for _, t := range terms {
		if len(t.Words) == 0 {
			continue
		}
		part := "to_tsquery('agora_search', " + placeholder(memoryTermWords(t)) + ")"
		if t.Literal != "" {
			part = "(" + part + " || phraseto_tsquery('agora_search', " + placeholder(t.Literal) + "))"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "(" + strings.Join(parts, " && ") + ")", args
}

func memoryTermWords(t domain.MemorySearchTerm) string {
	quoted := make([]string, 0, len(t.Words))
	for _, w := range t.Words {
		quoted = append(quoted, "'"+w+"'")
	}
	out := strings.Join(quoted, " <-> ")
	if t.Prefix {
		out += ":*"
	}
	return out
}
