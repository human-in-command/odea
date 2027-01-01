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

type MemorySearchScope = apiv3.MemorySearchScope

const (
	MemorySearchScopeThreads   = apiv3.MemorySearchScopeThreads
	MemorySearchScopeMessages  = apiv3.MemorySearchScopeMessages
	MemorySearchScopeDocuments = apiv3.MemorySearchScopeDocuments
	MemorySearchScopeDecisions = apiv3.MemorySearchScopeDecisions
)

type MemoryResultKind = apiv3.MemoryResultKind

const (
	MemoryResultKindThread   = apiv3.MemoryResultKindThread
	MemoryResultKindMessage  = apiv3.MemoryResultKindMessage
	MemoryResultKindDocument = apiv3.MemoryResultKindDocument
	MemoryResultKindDecision = apiv3.MemoryResultKindDecision
)

const (
	MemorySearchPrefixMinRunes  = 4
	MemorySearchMaxTerms        = 8
	MemorySearchMaxWordRunes    = 64
	MemorySearchMaxLiteralWords = 32
	MemorySearchMaxLiteralRunes = 512
	MemorySearchLimitDefault    = 10
	MemorySearchLimitMax        = 20
)

type MemorySearchInput struct {
	Text     string
	Scope    string
	ThreadID int64
	Project  string
	Before   string
	Limit    int
}

// The text index keeps such a group whole, so its words alone would not find it.
const memorySearchJoiners = "./@-"

// A literal is text to compare, never query syntax.
type MemorySearchTerm struct {
	Words   []string
	Prefix  bool
	Literal string
}

type MemoryCursor struct {
	At   time.Time
	Kind MemoryResultKind
	ID   int64
}

type MemorySearchQuery struct {
	Terms    []MemorySearchTerm
	Scope    MemorySearchScope
	ThreadID int64
	Project  string
	Before   *MemoryCursor
	Limit    int
}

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

func MemorySearchTooBroad() *Refusal {
	return InvalidInput(apiv3.CodeSearchTooBroad,
		"The search took too long: it had too much to look through.",
		"Add a rarer word, or narrow it to one kind of item (--in) or one thread (--thread).")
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

func parseMemorySearchTerms(text string) (terms []MemorySearchTerm, tooMany bool) {
	seen := make(map[string]bool)
	for i, chunk := range splitMemorySearchQuotes(text) {
		found := []MemorySearchTerm{memorySearchPhrase(chunk)}
		if i%2 == 0 {
			found = memorySearchFreeTerms(chunk)
		}
		for _, t := range found {
			if len(t.Words) == 0 {
				continue
			}
			if t.tooLong() {
				return nil, true
			}
			key := strings.Join(t.Words, " ") + "|" + strconv.FormatBool(t.Prefix) + "|" + t.Literal
			if !seen[key] {
				seen[key] = true
				terms = append(terms, t)
			}
		}
	}
	if len(terms) > MemorySearchMaxTerms {
		return nil, true
	}
	return terms, false
}

func (t MemorySearchTerm) tooLong() bool {
	if t.Literal != "" {
		return len(t.Words) > MemorySearchMaxLiteralWords
	}
	return len(t.Words) > MemorySearchMaxTerms
}

func memorySearchFreeTerms(text string) []MemorySearchTerm {
	terms := []MemorySearchTerm{}
	for _, group := range strings.Fields(text) {
		words := memorySearchWords(group)
		literal := memorySearchLiteral(trimMemorySearchGroup(group))
		if literal == "" {
			for _, w := range words {
				terms = append(terms, memorySearchWord(w))
			}
			continue
		}
		if len(words) == 0 {
			continue
		}
		t := memorySearchExactTerm(words)
		t.Prefix = memorySearchWord(words[len(words)-1]).Prefix
		t.Literal = literal
		terms = append(terms, t)
	}
	return terms
}

func trimMemorySearchGroup(group string) string {
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) }
	group = strings.TrimRightFunc(group, func(r rune) bool { return !inWord(r) && r != '/' })
	return strings.TrimLeftFunc(group, func(r rune) bool { return !inWord(r) && r != '/' && r != '.' && r != '~' })
}

func memorySearchLiteral(text string) string {
	if !strings.ContainsAny(text, memorySearchJoiners) {
		return ""
	}
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, " ")))
	if utf8.RuneCountInString(text) > MemorySearchMaxLiteralRunes {
		return ""
	}
	return text
}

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

func memorySearchWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	})
}

func memorySearchWord(w string) MemorySearchTerm {
	cut, wasCut := cutMemorySearchWord(w)
	return MemorySearchTerm{
		Words:  []string{cut},
		Prefix: wasCut || utf8.RuneCountInString(cut) >= MemorySearchPrefixMinRunes,
	}
}

func memorySearchPhrase(text string) MemorySearchTerm {
	t := memorySearchExactTerm(memorySearchWords(text))
	t.Literal = memorySearchLiteral(text)
	return t
}

func memorySearchExactTerm(words []string) MemorySearchTerm {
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

func (c MemoryCursor) Encode() string {
	return fmt.Sprintf("%s:%d:%d", c.Kind, c.ID, c.At.UnixMilli())
}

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
