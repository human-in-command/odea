package domain

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

// MemorySearchScope aliases apiv3.MemorySearchScope: the closed list is
// defined once in shared/apiv3.
type MemorySearchScope = apiv3.MemorySearchScope

// Memory search scopes.
const (
	MemorySearchScopeThreads   = apiv3.MemorySearchScopeThreads
	MemorySearchScopeMessages  = apiv3.MemorySearchScopeMessages
	MemorySearchScopeDocuments = apiv3.MemorySearchScopeDocuments
	MemorySearchScopeDecisions = apiv3.MemorySearchScopeDecisions
)

// MemoryResultKind aliases apiv3.MemoryResultKind.
type MemoryResultKind = apiv3.MemoryResultKind

// Memory result kinds.
const (
	MemoryResultKindThread   = apiv3.MemoryResultKindThread
	MemoryResultKindMessage  = apiv3.MemoryResultKindMessage
	MemoryResultKindDocument = apiv3.MemoryResultKindDocument
	MemoryResultKindDecision = apiv3.MemoryResultKindDecision
)

// Bounds of a memory search.
const (
	// MemorySearchPrefixMinRunes is the length from which a word also finds
	// the longer words it starts (plurals, conjugations).
	MemorySearchPrefixMinRunes = 4
	// MemorySearchMaxTerms caps the terms of a query, and the words of a phrase.
	MemorySearchMaxTerms = 8
	// MemorySearchMaxWordRunes caps one word; a longer word is cut and kept
	// as a prefix.
	MemorySearchMaxWordRunes = 64
	// MemorySearchLimitDefault and MemorySearchLimitMax bound a result page.
	MemorySearchLimitDefault = 10
	MemorySearchLimitMax     = 20
)

// MemorySearchInput is a memory search as the caller typed it.
type MemorySearchInput struct {
	Text     string
	Scope    string
	ThreadID int64
	Project  string
	Before   string
	Limit    int
}

// MemorySearchTerm is one required term: a single word, matched as a prefix
// when Prefix is set and exactly otherwise, or a phrase of several words
// matched exactly and in order. A word holds only letters, digits and marks.
type MemorySearchTerm struct {
	Words  []string
	Prefix bool
}

// MemoryCursor marks the last result of a page: the next page starts strictly
// before it, results being ordered by time, then kind, then id, descending.
type MemoryCursor struct {
	At   time.Time
	Kind MemoryResultKind
	ID   int64
}

// MemorySearchQuery is a validated memory search: every term is required.
type MemorySearchQuery struct {
	Terms    []MemorySearchTerm
	Scope    MemorySearchScope // empty: every kind
	ThreadID int64             // 0: every thread
	Project  string            // empty: every project
	Before   *MemoryCursor     // nil: first page
	Limit    int
}

// BuildMemorySearchQuery turns a typed search into a query, or refuses it.
func BuildMemorySearchQuery(in MemorySearchInput) (MemorySearchQuery, *Refusal) {
	q := MemorySearchQuery{
		ThreadID: in.ThreadID,
		Project:  strings.TrimSpace(in.Project),
		Limit:    clampMemorySearchLimit(in.Limit),
	}
	if scope := strings.TrimSpace(in.Scope); scope != "" {
		q.Scope = MemorySearchScope(scope)
		if !q.Scope.Valid() {
			return MemorySearchQuery{}, memorySearchFieldRefusal("in",
				fmt.Sprintf("Unknown search scope %q.", scope),
				"Use threads, messages, documents or decisions, or leave it empty.")
		}
	}
	if in.ThreadID < 0 {
		return MemorySearchQuery{}, memorySearchFieldRefusal("thread",
			"The thread number must be positive.", "Give a thread number, or leave it empty.")
	}
	if raw := strings.TrimSpace(in.Before); raw != "" {
		cur, ok := ParseMemoryCursor(raw)
		if !ok {
			return MemorySearchQuery{}, memorySearchFieldRefusal("before",
				"The page cursor is unreadable.", "Pass the next cursor of the previous page unchanged.")
		}
		q.Before = &cur
	}
	terms, tooMany := parseMemorySearchTerms(in.Text)
	if tooMany {
		return MemorySearchQuery{}, memorySearchFieldRefusal("q",
			fmt.Sprintf("The search has more than %d terms, or a phrase of more than %d words.", MemorySearchMaxTerms, MemorySearchMaxTerms),
			"Keep the most specific words.")
	}
	if len(terms) == 0 && q.Scope != MemorySearchScopeDecisions {
		return MemorySearchQuery{}, InvalidInput(apiv3.CodeSearchQueryRequired,
			"The search has no word to look for.",
			"Give at least one word; only a search of decisions may have none.",
			apiv3.FieldProblem{Name: "q", Problem: "has no word"})
	}
	q.Terms = terms
	return q, nil
}

// MemorySearchTooBroad is the refusal of a search that took too long.
func MemorySearchTooBroad() *Refusal {
	return InvalidInput(apiv3.CodeSearchTooBroad,
		"The search took too long: its words match too many items.",
		"Add a word, or limit the search to one thread.")
}

func memorySearchFieldRefusal(field, why, whatToDo string) *Refusal {
	return InvalidInput(apiv3.CodeInvalidField, why, whatToDo,
		apiv3.FieldProblem{Name: field, Problem: "invalid"})
}

func clampMemorySearchLimit(limit int) int {
	switch {
	case limit <= 0:
		return MemorySearchLimitDefault
	case limit > MemorySearchLimitMax:
		return MemorySearchLimitMax
	default:
		return limit
	}
}

// parseMemorySearchTerms splits text into required terms. Text between double
// quotes is a phrase; every other word is a term of its own. Anything that is
// not a letter, a digit or a mark separates words and is dropped. Duplicate
// terms are kept once. tooMany reports a query over MemorySearchMaxTerms.
func parseMemorySearchTerms(text string) (terms []MemorySearchTerm, tooMany bool) {
	seen := make(map[string]bool)
	add := func(t MemorySearchTerm) {
		if len(t.Words) == 0 {
			return
		}
		key := strings.Join(t.Words, " ") + "|" + strconv.FormatBool(t.Prefix)
		if seen[key] {
			return
		}
		seen[key] = true
		terms = append(terms, t)
	}
	for i, chunk := range splitMemorySearchQuotes(text) {
		words := memorySearchWords(chunk)
		if i%2 == 1 {
			if len(words) > MemorySearchMaxTerms {
				return nil, true
			}
			add(memorySearchPhrase(words))
			continue
		}
		for _, w := range words {
			add(memorySearchWord(w))
		}
	}
	if len(terms) > MemorySearchMaxTerms {
		return nil, true
	}
	return terms, false
}

// splitMemorySearchQuotes cuts text at each quote mark: odd chunks are
// quoted. An unclosed quote runs to the end of the text.
func splitMemorySearchQuotes(text string) []string {
	chunks := []string{}
	var b strings.Builder
	for _, r := range text {
		if isMemorySearchQuote(r) {
			chunks = append(chunks, b.String())
			b.Reset()
			continue
		}
		b.WriteRune(r)
	}
	return append(chunks, b.String())
}

func isMemorySearchQuote(r rune) bool {
	switch r {
	case '"', '“', '”', '«', '»':
		return true
	default:
		return false
	}
}

// memorySearchWords lowercases text and returns its words.
func memorySearchWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
}

// memorySearchWord makes a free word a term: a prefix from
// MemorySearchPrefixMinRunes on, or when the word had to be cut.
func memorySearchWord(w string) MemorySearchTerm {
	cut, wasCut := cutMemorySearchWord(w)
	return MemorySearchTerm{
		Words:  []string{cut},
		Prefix: wasCut || utf8.RuneCountInString(cut) >= MemorySearchPrefixMinRunes,
	}
}

// memorySearchPhrase makes quoted words an exact term.
func memorySearchPhrase(words []string) MemorySearchTerm {
	out := make([]string, 0, len(words))
	for _, w := range words {
		cut, _ := cutMemorySearchWord(w)
		out = append(out, cut)
	}
	return MemorySearchTerm{Words: out}
}

func cutMemorySearchWord(w string) (string, bool) {
	if utf8.RuneCountInString(w) <= MemorySearchMaxWordRunes {
		return w, false
	}
	return string([]rune(w)[:MemorySearchMaxWordRunes]), true
}

// Encode writes the cursor as "<kind>:<id>:<unix milliseconds>".
func (c MemoryCursor) Encode() string {
	return fmt.Sprintf("%s:%d:%d", c.Kind, c.ID, c.At.UnixMilli())
}

// ParseMemoryCursor reads a cursor written by Encode.
func ParseMemoryCursor(raw string) (MemoryCursor, bool) {
	parts := strings.Split(raw, ":")
	if len(parts) != 3 {
		return MemoryCursor{}, false
	}
	kind := MemoryResultKind(parts[0])
	id, errID := strconv.ParseInt(parts[1], 10, 64)
	ms, errAt := strconv.ParseInt(parts[2], 10, 64)
	if !kind.Valid() || errID != nil || id <= 0 || errAt != nil || ms < 0 {
		return MemoryCursor{}, false
	}
	return MemoryCursor{At: time.UnixMilli(ms).UTC(), Kind: kind, ID: id}, true
}
