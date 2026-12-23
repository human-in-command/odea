package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"odea/shared/apiv3"
)

const (
	// MemorySearchTimeout is the time a search has before it is too broad.
	MemorySearchTimeout = 2 * time.Second
	// MemoryExcerptMaxRunes caps the excerpt of a result.
	MemoryExcerptMaxRunes = 200
	// memoryExcerptLeadRunes is the text kept before the first word found.
	memoryExcerptLeadRunes = 60
	// memoryExcerptTitleRunes caps the title that opens a document's excerpt.
	memoryExcerptTitleRunes = 80
	// MemoryDecisionQuestionMaxRunes caps the question of a decision result.
	MemoryDecisionQuestionMaxRunes = 500
	// MemoryDecisionAnswerMaxRunes caps the answer of a decision result.
	MemoryDecisionAnswerMaxRunes = 1000
	// MemoryDecisionAnswerTextMaxRunes caps the written words of a decision
	// result.
	MemoryDecisionAnswerTextMaxRunes = 1000
)

// MemoryDecisionFields are the separate fields of a decision result, each cut
// to its cap. Empty when the result is not a decision. Automatic is set for
// every reader of the result: AutomaticField is deliberately not used here,
// because it shows the mark to the human only, and an agent reading a search
// must not take an automatic answer for one the person typed.
type MemoryDecisionFields struct {
	Question   string
	Answer     string
	AnswerText string
	Automatic  bool
}

// MemoryMatch is one object a search found, before access is checked again.
type MemoryMatch struct {
	Kind          MemoryResultKind
	ID            int64
	ThreadID      int64 // the thread through which the actor reaches it
	ThreadSubject string
	At            time.Time
	AuthorAgentID int64  // 0: unknown
	Title         string // a document's title
	Text          string
	DeckState     DeckState            // a document's state
	Decision      MemoryDecisionSource // where a decision is read from
	// DecisionFields holds a decision's separate fields; empty otherwise.
	DecisionFields MemoryDecisionFields
}

// MemoryJoinable is a thread the actor may join where the search found
// matches: how many, never which ones.
type MemoryJoinable struct {
	ThreadID int64
	Subject  string
	Matches  int
}

// MemorySearchPage is one page of a search. Terms are what it looked for; Next
// is nil on the last page.
type MemorySearchPage struct {
	Terms    []MemorySearchTerm
	Matches  []MemoryMatch
	Joinable []MemoryJoinable
	Next     *MemoryCursor
}

// CheckMemorySearchActor refuses the callers that own no reading: a machine
// without a session, and a guest.
func CheckMemorySearchActor(actor Actor) *Refusal {
	switch actor.Kind {
	case ActorSession, ActorOperator:
		return nil
	case ActorMachine:
		return Forbidden(apiv3.CodeSessionRequired,
			"A search reads what one session may read, and this call names none.",
			"Provide X-Odea-Session alongside X-Odea-Token.")
	default:
		return Forbidden(apiv3.CodeAccessDenied,
			"This access does not allow searching.",
			"Search from a session or from the interface.")
	}
}

// MemoryMatchFromDecision presents a decision as a search result. Text, and so
// the excerpt, is unchanged; the separate fields are capped here.
func MemoryMatchFromDecision(d MemoryDecision) MemoryMatch {
	text := d.Answer
	if d.Question != "" {
		text = d.Question + " → " + d.Answer
	}
	return MemoryMatch{
		Kind:     MemoryResultKindDecision,
		ID:       d.ID,
		ThreadID: d.ThreadID,
		At:       d.At,
		Text:     text,
		Decision: d.Source,
		DecisionFields: MemoryDecisionFields{
			Question:   clipMemoryRecallRunes(d.Question, MemoryDecisionQuestionMaxRunes),
			Answer:     clipMemoryRecallRunes(d.Choice, MemoryDecisionAnswerMaxRunes),
			AnswerText: clipMemoryRecallRunes(d.Words, MemoryDecisionAnswerTextMaxRunes),
			Automatic:  d.Automatic,
		},
	}
}

// ReadableBy reports whether the actor, whose access to the match's thread is
// access, may read the match. The search reads a document as it stands: a draft
// of any round holds text not delivered yet, so only sessions find it. A
// decision is never asked: its source already answered.
func (m MemoryMatch) ReadableBy(actor Actor, access ThreadReadAccess) bool {
	switch m.Kind {
	case MemoryResultKindThread:
		return access.ReadsContent()
	case MemoryResultKindMessage:
		return access.CanReadMessage(m.ID)
	case MemoryResultKindDocument:
		if actor.Kind != ActorSession && m.DeckState == DeckStateDraft {
			return false
		}
		return access.ReadsContent()
	default:
		return false
	}
}

// Cursor returns the cursor that starts the page after m.
func (m MemoryMatch) Cursor() MemoryCursor {
	return MemoryCursor{At: m.At.Truncate(time.Millisecond), Kind: m.Kind, ID: m.ID}
}

// SortMemoryMatches orders matches as MemoryCursor does: by time to the
// millisecond, then kind, then id, descending.
func SortMemoryMatches(ms []MemoryMatch) {
	slices.SortStableFunc(ms, func(a, b MemoryMatch) int {
		return cmp.Or(
			cmp.Compare(b.At.UnixMilli(), a.At.UnixMilli()),
			cmp.Compare(b.Kind, a.Kind),
			cmp.Compare(b.ID, a.ID),
		)
	})
}

// OpenCommand returns the command that opens the match.
func (m MemoryMatch) OpenCommand() string {
	switch m.Kind {
	case MemoryResultKindMessage:
		return fmt.Sprintf("odea read %d --since %d", m.ThreadID, m.ID-1)
	case MemoryResultKindDocument:
		return fmt.Sprintf("odea doc %d %d", m.ThreadID, m.ID)
	case MemoryResultKindDecision:
		if m.Decision == MemoryDecisionSourceCard {
			return fmt.Sprintf("odea show-request %d", m.ID)
		}
		return fmt.Sprintf("odea decisions %d", m.ThreadID)
	default:
		return fmt.Sprintf("odea thread %d", m.ThreadID)
	}
}

// JoinCommand returns the command that joins the thread.
func (j MemoryJoinable) JoinCommand() string {
	return fmt.Sprintf(`odea join %d "<why>"`, j.ThreadID)
}

// Excerpt returns at most MemoryExcerptMaxRunes runes of the match around the
// first term found. A document's excerpt opens with its title.
func (m MemoryMatch) Excerpt(terms []MemorySearchTerm) string {
	if m.Title == "" {
		return memoryExcerpt(m.Text, terms, MemoryExcerptMaxRunes)
	}
	title, _ := foldMemoryRecallText(m.Title, memoryExcerptTitleRunes)
	const separator = " — "
	body := memoryExcerpt(m.Text, terms, MemoryExcerptMaxRunes-len([]rune(title+separator)))
	if body == "" {
		return title
	}
	return title + separator + body
}

// memoryExcerpt returns at most maxRunes runes of text on one line, starting
// shortly before the first term found, or at its beginning when none is.
func memoryExcerpt(text string, terms []MemorySearchTerm, maxRunes int) string {
	runes := []rune(strings.Join(strings.Fields(text), " "))
	if len(runes) <= maxRunes {
		return string(runes)
	}
	start := 0
	if at := findMemoryTerm(runes, terms); at > memoryExcerptLeadRunes {
		start = at - memoryExcerptLeadRunes
		for start < at && runes[start-1] != ' ' {
			start++
		}
	}
	if start == 0 {
		out, _ := foldMemoryRecallText(string(runes), maxRunes)
		return out
	}
	out, _ := foldMemoryRecallText(string(runes[start:]), maxRunes-1)
	return "…" + out
}

// findMemoryTerm returns the position in text of the first term found, at the
// start of a word and whatever the case and accents, or -1.
func findMemoryTerm(text []rune, terms []MemorySearchTerm) int {
	folded, origin := foldMemoryRunes(text)
	first := -1
	for _, t := range terms {
		for _, needle := range []string{t.Literal, t.Words[0]} {
			if at := indexMemoryWord(folded, needle); at >= 0 && (first < 0 || origin[at] < first) {
				first = origin[at]
				break
			}
		}
	}
	return first
}

// indexMemoryWord returns where needle first starts a word of folded, or -1.
func indexMemoryWord(folded []rune, needle string) int {
	want, _ := foldMemoryRunes([]rune(needle))
	if len(want) == 0 {
		return -1
	}
	for i := 0; i+len(want) <= len(folded); i++ {
		if i > 0 && (unicode.IsLetter(folded[i-1]) || unicode.IsDigit(folded[i-1])) {
			continue
		}
		if slices.Equal(folded[i:i+len(want)], want) {
			return i
		}
	}
	return -1
}

// foldMemoryRunes lowers text and drops its accents; origin gives, for each
// folded rune, the position it comes from.
func foldMemoryRunes(text []rune) (folded []rune, origin []int) {
	folded, origin = make([]rune, 0, len(text)), make([]int, 0, len(text))
	for i, r := range text {
		if unicode.IsMark(r) {
			continue
		}
		r = unicode.ToLower(r)
		plain := []rune(foldLatinRune(r))
		if len(plain) == 0 {
			plain = []rune{r}
		}
		for _, p := range plain {
			folded, origin = append(folded, p), append(origin, i)
		}
	}
	return folded, origin
}
