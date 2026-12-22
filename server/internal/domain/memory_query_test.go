package domain

import (
	"reflect"
	"strings"
	"testing"
	"time"
	"unicode"

	"odea/shared/apiv3"
)

func mustMemoryQuery(t *testing.T, in MemorySearchInput) MemorySearchQuery {
	t.Helper()
	q, ref := BuildMemorySearchQuery(in)
	if ref != nil {
		t.Fatalf("BuildMemorySearchQuery(%+v) refused: %s %s", in, ref.Code, ref.Why)
	}
	return q
}

func wantMemoryRefusal(t *testing.T, in MemorySearchInput, code apiv3.RefusalCode) {
	t.Helper()
	_, ref := BuildMemorySearchQuery(in)
	if ref == nil || ref.Code != code {
		t.Fatalf("BuildMemorySearchQuery(%+v) = %v, want refusal %s", in, ref, code)
	}
	if ref.Status != statusUnprocessableEntity || ref.WhatToDo == "" {
		t.Fatalf("refusal %s: status %d, what_to_do %q", code, ref.Status, ref.WhatToDo)
	}
}

func TestMemoryQueryLongWordsArePrefixesShortWordsExact(t *testing.T) {
	t.Parallel()
	q := mustMemoryQuery(t, MemorySearchInput{Text: "Relève de l'API"})
	want := []MemorySearchTerm{
		{Words: []string{"relève"}, Prefix: true},
		{Words: []string{"de"}},
		{Words: []string{"l"}},
		{Words: []string{"api"}},
	}
	if !reflect.DeepEqual(q.Terms, want) {
		t.Fatalf("terms = %+v, want %+v", q.Terms, want)
	}
}

func TestMemoryQueryQuotedTextIsAnExactPhrase(t *testing.T) {
	t.Parallel()
	q := mustMemoryQuery(t, MemorySearchInput{Text: `bilan "Note de RELÈVE" «fil long`})
	want := []MemorySearchTerm{
		{Words: []string{"bilan"}, Prefix: true},
		{Words: []string{"note", "de", "relève"}},
		{Words: []string{"fil", "long"}},
	}
	if !reflect.DeepEqual(q.Terms, want) {
		t.Fatalf("terms = %+v, want %+v", q.Terms, want)
	}
}

func TestMemoryQueryDropsDuplicateTerms(t *testing.T) {
	t.Parallel()
	q := mustMemoryQuery(t, MemorySearchInput{Text: "Relève relève RELÈVE"})
	if len(q.Terms) != 1 {
		t.Fatalf("terms = %+v, want one", q.Terms)
	}
}

func TestMemoryQueryKeepsOnlyLettersDigitsAndMarks(t *testing.T) {
	t.Parallel()
	for _, hostile := range []string{
		`a&b | c!d:*e (f)`,
		`'g' \h <-> i'`,
		`x' OR 1=1; DROP TABLE messages;--`,
		`j%_k "l & m:*" n<2>o`,
		"tab\tnew\nline\x00nul",
	} {
		assertMemoryWordsClean(t, mustMemoryQuery(t, MemorySearchInput{Text: hostile}))
	}
}

func assertMemoryWordsClean(t *testing.T, q MemorySearchQuery) {
	t.Helper()
	if len(q.Terms) == 0 {
		t.Fatal("no term kept")
	}
	for _, term := range q.Terms {
		for _, w := range term.Words {
			if w == "" {
				t.Fatalf("empty word in %+v", term)
			}
			for _, r := range w {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) {
					t.Fatalf("word %q keeps %q", w, r)
				}
			}
		}
	}
}

func TestMemoryQueryCutsALongWordAndKeepsItAsPrefix(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", MemorySearchMaxWordRunes+30)
	q := mustMemoryQuery(t, MemorySearchInput{Text: "ab" + " " + long})
	got := q.Terms[1]
	if len([]rune(got.Words[0])) != MemorySearchMaxWordRunes || !got.Prefix {
		t.Fatalf("long word term = %d runes, prefix %v", len([]rune(got.Words[0])), got.Prefix)
	}
	q = mustMemoryQuery(t, MemorySearchInput{Text: `"` + long + `"`})
	if len([]rune(q.Terms[0].Words[0])) != MemorySearchMaxWordRunes {
		t.Fatalf("quoted long word not cut: %d runes", len([]rune(q.Terms[0].Words[0])))
	}
}

func TestMemoryQueryWithoutWordIsRefusedExceptForDecisions(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"", "   ", `"" ' & | !:* ()`} {
		wantMemoryRefusal(t, MemorySearchInput{Text: text}, apiv3.CodeSearchQueryRequired)
		wantMemoryRefusal(t, MemorySearchInput{Text: text, Scope: "messages"}, apiv3.CodeSearchQueryRequired)
		q := mustMemoryQuery(t, MemorySearchInput{Text: text, Scope: "decisions", ThreadID: 259})
		if len(q.Terms) != 0 || q.Scope != MemorySearchScopeDecisions || q.ThreadID != 259 {
			t.Fatalf("decisions without word = %+v", q)
		}
	}
}

func TestMemoryQueryRefusesTooManyTerms(t *testing.T) {
	t.Parallel()
	words := make([]string, 0, MemorySearchMaxTerms+1)
	for i := 0; i <= MemorySearchMaxTerms; i++ {
		words = append(words, strings.Repeat("w", i+1))
	}
	wantMemoryRefusal(t, MemorySearchInput{Text: strings.Join(words, " ")}, apiv3.CodeInvalidField)
	wantMemoryRefusal(t, MemorySearchInput{Text: `"` + strings.Join(words, " ") + `"`}, apiv3.CodeInvalidField)
	mustMemoryQuery(t, MemorySearchInput{Text: strings.Join(words[:MemorySearchMaxTerms], " ")})
}

func TestMemoryQueryClampsTheLimit(t *testing.T) {
	t.Parallel()
	for limit, want := range map[int]int{-3: 10, 0: 10, 1: 1, 15: 15, 20: 20, 21: 20, 1000: 20} {
		if got := mustMemoryQuery(t, MemorySearchInput{Text: "x", Limit: limit}).Limit; got != want {
			t.Errorf("limit %d → %d, want %d", limit, got, want)
		}
	}
}

func TestMemoryQueryValidatesScopeThreadAndCursor(t *testing.T) {
	t.Parallel()
	for _, scope := range apiv3.AllMemorySearchScopes() {
		if got := mustMemoryQuery(t, MemorySearchInput{Text: "x", Scope: " " + string(scope) + " "}).Scope; got != scope {
			t.Errorf("scope %q → %q", scope, got)
		}
	}
	wantMemoryRefusal(t, MemorySearchInput{Text: "x", Scope: "files"}, apiv3.CodeInvalidField)
	wantMemoryRefusal(t, MemorySearchInput{Text: "x", Scope: "all"}, apiv3.CodeInvalidField)
	wantMemoryRefusal(t, MemorySearchInput{Text: "x", ThreadID: -1}, apiv3.CodeInvalidField)
	for _, bad := range []string{"x", "message:12", "message:0:5", "file:12:5", "message:12:-1", "message:a:5", "message:12:5:9"} {
		wantMemoryRefusal(t, MemorySearchInput{Text: "x", Before: bad}, apiv3.CodeInvalidField)
	}
	q := mustMemoryQuery(t, MemorySearchInput{Text: "x", Project: "  odea  "})
	if q.Project != "odea" || q.Before != nil || q.Scope != "" {
		t.Fatalf("query = %+v", q)
	}
}

func TestMemoryCursorRoundTrip(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 13, 3, 4, 567_000_000, time.UTC)
	for _, kind := range apiv3.AllMemoryResultKinds() {
		cur := MemoryCursor{At: at, Kind: kind, ID: 229339}
		q := mustMemoryQuery(t, MemorySearchInput{Text: "x", Before: cur.Encode()})
		if q.Before == nil || *q.Before != cur {
			t.Fatalf("cursor %q read back as %+v", cur.Encode(), q.Before)
		}
	}
}

func TestMemorySearchTooBroadSaysWhatToDo(t *testing.T) {
	t.Parallel()
	ref := MemorySearchTooBroad()
	if ref.Code != apiv3.CodeSearchTooBroad || ref.Why == "" || ref.WhatToDo == "" {
		t.Fatalf("refusal = %+v", ref)
	}
}

func TestMemoryQueryKeepsPathsAndIdentifiersAsTyped(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]MemorySearchTerm{
		"a/b.go":           {Words: []string{"a", "b", "go"}, Literal: "a/b.go"},
		"/etc/hosts":       {Words: []string{"etc", "hosts"}, Prefix: true, Literal: "/etc/hosts"},
		"2026-12-22":       {Words: []string{"2026", "12", "22"}, Literal: "2026-12-22"},
		`"see a/b.go now"`: {Words: []string{"see", "a", "b", "go", "now"}, Literal: "see a/b.go now"},
	} {
		if q := mustMemoryQuery(t, MemorySearchInput{Text: text}); !reflect.DeepEqual(q.Terms, []MemorySearchTerm{want}) {
			t.Errorf("%s: terms = %+v, want %+v", text, q.Terms, want)
		}
	}
	q := mustMemoryQuery(t, MemorySearchInput{Text: "(voir ./cmd/Main.go)."})
	want := []MemorySearchTerm{
		{Words: []string{"voir"}, Prefix: true},
		{Words: []string{"cmd", "main", "go"}, Literal: "./cmd/Main.go"},
	}
	if !reflect.DeepEqual(q.Terms, want) {
		t.Errorf("terms = %+v, want %+v", q.Terms, want)
	}
}

func TestMemoryQueryWithoutJoinerHasNoLiteral(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"session_id", "bilan.", "l'API", "fin -", `"note de relève"`} {
		for _, term := range mustMemoryQuery(t, MemorySearchInput{Text: text}).Terms {
			if term.Literal != "" {
				t.Errorf("%s: literal %q", text, term.Literal)
			}
		}
	}
}

func TestMemoryQueryALongPathIsOneTerm(t *testing.T) {
	t.Parallel()
	const path = "server/internal/adapters/httpapi/memory/handlers_memory_search_routes_test.go"
	for _, text := range []string{path, `"` + path + `"`} {
		if q := mustMemoryQuery(t, MemorySearchInput{Text: text}); len(q.Terms) != 1 || q.Terms[0].Literal != path {
			t.Errorf("%s: terms = %+v", text, q.Terms)
		}
	}
	wantMemoryRefusal(t, MemorySearchInput{Text: strings.Repeat("a/", MemorySearchMaxLiteralWords+1)}, apiv3.CodeInvalidField)
}

func TestMemoryQueryLiteralHoldsNoControlCharacter(t *testing.T) {
	t.Parallel()
	q := mustMemoryQuery(t, MemorySearchInput{Text: "a/b\x00c.go \xffd/e"})
	for _, term := range q.Terms {
		if strings.ContainsFunc(term.Literal, unicode.IsControl) || strings.ToValidUTF8(term.Literal, "") != term.Literal {
			t.Errorf("literal %q", term.Literal)
		}
	}
}
