package postgres

import (
	"reflect"
	"testing"

	"odea/server/internal/domain"
)

func TestMemoryTSQuerySQLRequiresEveryTermAndNumbersItsArguments(t *testing.T) {
	t.Parallel()
	expr, args := memoryTSQuerySQL([]domain.MemorySearchTerm{
		{Words: []string{"relève"}, Prefix: true},
		{Words: []string{"a", "b", "go"}, Literal: "a/b.go"},
	}, 4)
	const want = "(to_tsquery('agora_search', $4::text) && " +
		"(to_tsquery('agora_search', $5::text) || phraseto_tsquery('agora_search', $6::text)))"
	if expr != want {
		t.Errorf("expr = %s, want %s", expr, want)
	}
	if wantArgs := []any{"'relève':*", "'a' <-> 'b' <-> 'go'", "a/b.go"}; !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("args = %v, want %v", args, wantArgs)
	}
}

func TestMemoryTSQuerySQLWithoutTermIsEmpty(t *testing.T) {
	t.Parallel()
	if expr, args := memoryTSQuerySQL(nil, 1); expr != "" || args != nil {
		t.Errorf("got (%q, %v), want nothing", expr, args)
	}
}

// Whatever is typed only reaches SQL as an argument, and never as an operator
// inside a quoted word.
func TestMemoryTSQuerySQLNeverCarriesTypedTextInItsExpression(t *testing.T) {
	t.Parallel()
	q, ref := domain.BuildMemorySearchQuery(domain.MemorySearchInput{Text: `x'); DROP/TABLE.messages;-- & | !y`})
	if ref != nil {
		t.Fatalf("refused: %s", ref.Why)
	}
	expr, args := memoryTSQuerySQL(q.Terms, 1)
	if want := "(to_tsquery('agora_search', $1::text) && " +
		"(to_tsquery('agora_search', $2::text) || phraseto_tsquery('agora_search', $3::text)) && " +
		"to_tsquery('agora_search', $4::text))"; expr != want {
		t.Errorf("expr = %s, want %s", expr, want)
	}
	if want := []any{"'x'", "'drop' <-> 'table' <-> 'messages':*", "DROP/TABLE.messages", "'y'"}; !reflect.DeepEqual(args, want) {
		t.Errorf("args = %v, want %v", args, want)
	}
}
