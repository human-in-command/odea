package postgres

import (
	"strconv"
	"strings"

	"odea/server/internal/domain"
)

// memoryTSQuerySQL writes terms as one SQL text search query of the
// agora_search configuration, every term required, and returns the arguments
// of its placeholders, numbered from firstArg on. Without a term it returns an
// empty expression: the caller then matches everything.
//
// A term is found by its words or by its literal. Words hold only letters,
// digits and marks, and are quoted; a literal goes through phraseto_tsquery,
// which reads its text as data: neither can carry an operator.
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

// memoryTermWords writes the words of a term as to_tsquery reads them: quoted,
// in order, the last one as a prefix when the term says so.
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
